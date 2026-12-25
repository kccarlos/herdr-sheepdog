//! The figure for a browser: every skin becomes one small shader that marches its
//! distance function, so a pose can change by any amount on any frame.
use crate::rig::{Character, Face, Ref};
use crate::sdf::{Prim, Shape, Skin};
use glam::{Affine3A, Vec3};

const LIB: &str = "#version 300 es
precision highp float;precision highp int;
in vec2 P;layout(location=0) out vec4 C;layout(location=1) out vec4 Z;
uniform vec4 F0,F1,F2;uniform vec2 R;uniform vec4 T;uniform sampler2D G;
#define open F0.x
#define happy F0.y
#define gaze F0.zw
#define mouth F1.x
#define oh F1.y
#define flatb F1.z
#define brow F1.w
const float D=.017453293;
vec3 inv(int i,vec3 p){vec4 q=vec4(p,1);return vec3(dot(U[i],q),dot(U[i+1],q),dot(U[i+2],q));}
float smin(float a,float b,float k){float h=max(k-abs(a-b),0.)/k;return min(a,b)-h*h*k*.25;}
float cone(vec3 p,vec3 a,vec3 b,float r1,float r2){vec3 ba=b-a;float l2=max(dot(ba,ba),1e-6),rr=r1-r2,a2=l2-rr*rr;
 if(a2<=0.)return min(length(p-a)-r1,length(p-b)-r2);
 float il2=1./l2;vec3 pa=p-a;float y=dot(pa,ba),z=y-l2;vec3 w=pa*l2-ba*y;float x2=dot(w,w),y2=y*y*l2,z2=z*z*l2,k=sign(rr)*rr*rr*x2;
 if(sign(z)*a2*z2>k)return sqrt(x2+z2)*il2-r2;if(sign(y)*a2*y2<k)return sqrt(x2+y2)*il2-r1;return (sqrt(x2*a2*il2)+y*rr)*il2-r1;}
float ell(vec3 q,vec3 r){float k0=length(q/r),k1=length(q/(r*r));return k1<1e-6?-min(r.x,min(r.y,r.z)):k0*(k0-1.)/k1;}
float ring(vec3 q,float r,float t,float h){float th=clamp(atan(q.x,q.y),-h,h);vec2 e=q.xy-vec2(sin(th),cos(th))*r;return sqrt(dot(e,e)+q.z*q.z)-t;}
float flt(vec3 p,vec3 a,vec3 b,float ra,float rb,float s){vec3 f=vec3(1,1,1./s);float d=cone(p*f,a*f,b*f,ra,rb);return d>0.?d*max(s,.5):d*s;}
float arc(vec2 p,vec2 c,float r,float mid,float hf){vec2 q=p-c;float a=mod(atan(q.y,q.x)-mid+3.14159265,6.2831853)-3.14159265;
 if(abs(a)<=hf)return abs(length(q)-r);float e=mid+hf*(a<0.?-1.:1.);return length(q-vec2(cos(e),sin(e))*r);}
float seg(vec2 p,vec2 a,vec2 b){vec2 ab=b-a;return length(p-a-ab*clamp(dot(p-a,ab)/dot(ab,ab),0.,1.));}
vec3 c8(float a,float b,float c){return vec3(a,b,c)/255.;}
";

fn f(x: f32) -> String {
    format!("{:?}", (x * 1e5).round() / 1e5)
}
fn v3(p: Vec3) -> String {
    format!("vec3({},{},{})", f(p.x), f(p.y), f(p.z))
}

/// One line of the uniform array, in the order the shader reads it.
enum Slot {
    /// A point of a cone and its radius.
    Pt(usize, Vec3, f32),
    Inv(usize),
    /// A ball round a whole limb, to skip it when far.
    Ball(usize),
}
pub struct Plan {
    pub src: String,
    slots: Vec<Slot>,
}

pub fn plan(c: &dyn Character, s: &Skin) -> Plan {
    let mut slots: Vec<Slot> = vec![];
    let mut n = 0; // vec4s so far
    let mut invs: Vec<(usize, usize)> = vec![];
    let mut head = String::new();
    let mut part = |pr: &Prim, slots: &mut Vec<Slot>, n: &mut usize| -> String {
        if let Shape::Cone { a, b, ra, rb } = &pr.shape {
            slots.push(Slot::Pt(pr.bone, *a, *ra));
            slots.push(Slot::Pt(pr.bone, *b, *rb));
            *n += 2;
            return format!("cone(p,U[{0}].xyz,U[{1}].xyz,U[{0}].w,U[{1}].w)", *n - 2, *n - 1);
        }
        let k = match invs.iter().find(|x| x.0 == pr.bone) {
            Some(x) => x.1,
            None => {
                slots.push(Slot::Inv(pr.bone));
                *n += 3;
                invs.push((pr.bone, *n - 3));
                head += &format!("vec3 q{0}=inv({1},p);float s{0}=inversesqrt(dot(U[{1}].xyz,U[{1}].xyz));", pr.bone, *n - 3);
                *n - 3
            }
        };
        let _ = k;
        let q = format!("q{}", pr.bone);
        // Back to view units: a bone may be scaled.
        let d = match &pr.shape {
            Shape::Ellipsoid { c, r } => format!("ell({q}-{},{})", v3(*c), v3(*r)),
            Shape::Ring { c, r, t, axis, half } => {
                format!("ring(({q}-{}).{},{},{},{})", v3(*c), if *axis == 2 { "xyz" } else { "xzy" }, f(*r), f(*t), f(half.min(3.1416)))
            }
            Shape::Flat { a, b, ra, rb, s } => format!("flt({q},{},{},{},{},{})", v3(*a), v3(*b), f(*ra), f(*rb), f(*s)),
            Shape::Cone { .. } => unreachable!(),
        };
        format!("{d}*s{}", pr.bone)
    };
    let mut mask = String::new();
    let mut body = String::from("float c=1e3;");
    if let Some((core, nrm, at, half)) = &s.slab {
        // A band that hugs the skin it is wrapped round.
        for p in core {
            let e = part(p, &mut slots, &mut n);
            body += &format!("c=smin(c,{e},{});", f(0.10));
        }
        body += &format!(
            "vec2 w=vec2(abs(c-.012)-.012,abs(dot(q{}-{},{}))-{});c=length(max(w,0.))+min(max(w.x,w.y),0.)-.03;float d=c;",
            core[0].bone,
            v3(*at),
            v3(*nrm),
            f(*half)
        );
    } else {
        for p in &s.core {
            let e = part(p, &mut slots, &mut n);
            body += &format!("c=smin(c,{e},{});", f(s.k));
        }
        body += "float d=c,l;";
        for (i, l) in s.limbs.iter().enumerate() {
            slots.push(Slot::Ball(i));
            n += 1;
            let ball = n - 1;
            let mut t = String::from("l=1e3;");
            for p in l {
                let e = part(p, &mut slots, &mut n);
                t += &format!("l=smin(l,{e},.1);");
            }
            mask += &format!("if(length(P-U[{ball}].xy)<U[{ball}].w+r+{})nr|={};", f(s.k_limb), 1 << i);
            body += &format!("if((nr&{})!=0&&length(p-U[{ball}].xyz)-U[{ball}].w<d+{}){{{t}d=min(d,smin(c,l,{}));}}", 1 << i, f(s.k_limb), f(s.k_limb));
        }
    }
    let base = n;
    for r in c.gl_attr(s.id) {
        match r {
            Ref::Inv(b) => {
                slots.push(Slot::Inv(b));
                n += 3;
            }
        }
    }
    let lib = LIB.replacen("uniform vec4 F0", &format!("uniform vec4 U[{}];uniform vec4 F0", n.max(1)), 1);
    let src = format!(
        "{lib}#define A {base}\nint nr=0;\nfloat map(vec3 p){{{head}{body}return d;}}\nvec3 shade(vec3 p){{{}}}\nvoid put(float t){{float z=clamp(t/10.+.5,0.,1.)*255.;Z=vec4(floor(z)/255.,fract(z),0,1);}}
void main(){{float t=R.y,d=1.;
// T: tile size in pixels (0 on the coarse pass), the cell in the coarse sheet, the tile's radius.
gl_FragDepth=0.;if(T.x==0.){{float r=T.w;{mask}for(int i=0;i<48;i++){{d=map(vec3(P,t));if(d<T.w)break;t-=max(sqrt(d*d-T.w*T.w)*.92,.004);if(t<R.x)discard;}}put(t);C=vec4(1);Z.b=float(nr)/255.;return;}}
vec4 g=texelFetch(G,ivec2(T.yz)+ivec2(gl_FragCoord.xy/T.x),0);if(g.a==0.)discard;nr=int(g.b*255.+.5);t=((g.x*255.+g.y)/255.-.5)*10.+.002;
for(int i=0;i<40;i++){{d=map(vec3(P,t));if(d<.004)break;t-=max(d*.92,.003);if(t<R.x)discard;}}if(d>.03)discard;vec3 p=vec3(P,t);C=vec4(shade(p),{}./255.);put(t);gl_FragDepth=.5-t/10.;}}",
        c.gl_shade(s.id),
        s.id
    );
    Plan { src, slots }
}

/// Rect and depth range of the skin, then its uniforms. `b` maps bones into view space.
pub fn fill(p: &Plan, s: &Skin, b: &[Affine3A], out: &mut Vec<f32>) {
    let (lo, hi) = s.extent(b);
    out.extend([lo.x, lo.y, hi.x, hi.y, lo.z, hi.z]);
    for x in &p.slots {
        match x {
            Slot::Pt(k, a, r) => {
                let w = b[*k].transform_point3(*a);
                out.extend([w.x, w.y, w.z, *r]);
            }
            Slot::Inv(k) => {
                let m = b[*k].inverse();
                let (r, t) = (m.matrix3.transpose(), m.translation);
                for (row, d) in [(r.x_axis, t.x), (r.y_axis, t.y), (r.z_axis, t.z)] {
                    out.extend([row.x, row.y, row.z, d]);
                }
            }
            Slot::Ball(i) => {
                let (lo, hi) = s.bounds(&s.limbs[*i], b);
                let c = (lo + hi) * 0.5;
                out.extend([c.x, c.y, c.z, (hi - lo).length() * 0.5]);
            }
        }
    }
}
pub fn len(p: &Plan) -> usize {
    p.slots.iter().map(|s| if let Slot::Inv(_) = s { 12 } else { 4 }).sum()
}
pub fn face(f: &Face, out: &mut Vec<f32>) {
    out.extend([f.open, f.happy, f.gaze.x, f.gaze.y, f.mouth, f.oh, f.flat, f.brow, f.ears.x, f.ears.y, f.mic, f.busy]);
}
