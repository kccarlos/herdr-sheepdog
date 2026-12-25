//! The Sheepdog border collie.
use crate::pose;
use crate::rig::*;
use crate::sdf::{Prim, Shape, Skin};
use glam::{Affine3A, Quat, Vec2, Vec3};

pub const LINE: Rgb = [0x18, 0x18, 0x1C];
pub const CREAM: Rgb = [0xF5, 0xF2, 0xEA];

pub const PEL: usize = 1;
pub const SPINE: usize = 2;
pub const CHEST: usize = 3;
pub const BIB: usize = 4;
pub const NECK: usize = 5;
pub const HEAD: usize = 6;
pub const EAR: usize = 7; // L0 L1 R0 R1
pub const CUP: usize = 11; // headset
pub const MIC: usize = 12;
pub const LEG: usize = 13; // FL FR HL HR, 3 bones each
pub const TAIL: usize = 25; // 8 bones
pub const TAILN: usize = 8;

pose! {
    /// Everything an animator sets. Joint angles come out of it through IK.
    Pose {
        pel: Vec3 = v(0.0, 0.97, -0.55),
        pel_rot: Vec3 = Vec3::ZERO,
        spine: Vec3 = Vec3::ZERO,
        neck: Vec3 = v(18.0, 0.0, 0.0),
        head: Vec3 = Vec3::ZERO,
        ear_l: f32 = 0.0,
        ear_r: f32 = 0.0,
        ear_sway: f32 = 0.0,
        tail: Vec3 = v(35.0, 0.0, 9.0),
        wag: f32 = 0.0,
        fl: Vec3 = v(0.3, 0.13, 0.32),
        fr: Vec3 = v(-0.3, 0.13, 0.32),
        hl: Vec3 = v(0.32, 0.13, -0.62),
        hr: Vec3 = v(-0.32, 0.13, -0.62),
        pfl: f32 = 0.0, pfr: f32 = 0.0, phl: f32 = 0.0, phr: f32 = 0.0,
        knee_out: f32 = 0.15,
        elbow: Vec3 = v(0.0, 0.0, -1.0),
        breath: f32 = 0.0,
        open: f32 = 1.0, happy: f32 = 0.0, gaze: Vec2 = Vec2::ZERO,
        mouth: f32 = 0.0, oh: f32 = 0.0,
        // Trunk length, and how far the head is squashed (flatter and wider when positive).
        len: f32 = 1.0, sq: f32 = 0.0,
        // The headset slides after the head: roll, in degrees.
        gear: f32 = 0.0,
        mic: f32 = 0.0, busy: f32 = 0.0,
    }
}

const FORE: (f32, f32) = (0.44, 0.44);
const HIND: (f32, f32) = (0.46, 0.44);

pub struct Dog {
    skins: Vec<Skin>,
}

fn head_core() -> Vec<Prim> {
    let mut h = vec![
        ell(HEAD, v(0.0, 0.09, -0.02), v(1.00, 0.82, 0.82)),
        ell(HEAD, v(0.0, -0.22, 0.08), v(0.96, 0.58, 0.74)),
        ell(HEAD, v(0.0, -0.38, 0.50), v(0.45, 0.38, 0.42)),
    ];
    for s in [1.0f32, -1.0] {
        h.push(cone(HEAD, v(s * 0.70, -0.22, 0.05), v(s * 1.07, -0.36, -0.02), 0.13, 0.026));
        h.push(cone(HEAD, v(s * 0.66, -0.38, 0.06), v(s * 1.00, -0.60, 0.0), 0.13, 0.026));
        h.push(cone(HEAD, v(s * 0.52, -0.54, 0.08), v(s * 0.82, -0.80, 0.03), 0.13, 0.026));
    }
    h
}

impl Dog {
    pub fn new() -> Self {
        let mut skins = vec![];
        // 1 body, legs and tail
        let mut body = skin(
            1,
            vec![
                ell(PEL, v(0.0, 0.0, 0.0), v(0.56, 0.49, 0.54)),
                ell(SPINE, v(0.0, 0.0, 0.36), v(0.53, 0.48, 0.48)),
                ell(CHEST, v(0.0, 0.02, -0.02), v(0.53, 0.51, 0.48)),
                cone(NECK, v(0.0, 0.0, 0.0), v(0.0, 0.45, 0.0), 0.43, 0.42),
            ],
            0.30,
            0.036,
        );
        for i in 0..4 {
            let b = LEG + i * 3;
            let (l1, l2) = if i < 2 { FORE } else { HIND };
            let limb = if i < 2 {
                vec![
                    cone(b, v(0.0, 0.05, 0.0), v(0.0, l1, 0.0), 0.25, 0.20),
                    cone(b + 1, Vec3::ZERO, v(0.0, l2 - 0.02, 0.0), 0.20, 0.17),
                    ell(b + 2, v(0.0, 0.0, 0.07), v(0.21, 0.135, 0.26)),
                ]
            } else {
                vec![
                    cone(b, v(0.0, 0.02, 0.0), v(0.0, l1, 0.0), 0.36, 0.24),
                    cone(b + 1, Vec3::ZERO, v(0.0, l2 - 0.02, 0.0), 0.22, 0.15),
                    ell(b + 2, v(0.0, 0.0, 0.08), v(0.21, 0.135, 0.27)),
                ]
            };
            body.limbs.push(limb);
        }
        body.limbs.push(
            (0..TAILN)
                .map(|i| {
                    let r = |i: usize| [0.13, 0.15, 0.17, 0.18, 0.18, 0.16, 0.13, 0.09, 0.03][i];
                    cone(TAIL + i, Vec3::ZERO, v(0.0, 0.155, 0.0), r(i), r(i + 1))
                })
                .collect(),
        );
        body.k_limb = 0.09;
        skins.push(body);
        // 2 head
        skins.push(skin(2, head_core(), 0.10, 0.030));
        // 3 nose
        skins.push(skin(3, vec![ell(HEAD, v(0.0, -0.21, 0.88), v(0.165, 0.112, 0.10))], 0.05, 0.02));
        // 4, 5 ears
        for i in 0..2 {
            let b = EAR + i * 2;
            skins.push(skin(
                4 + i as u8,
                vec![flat(b, v(0.0, -0.10, 0.0), v(0.0, 0.34, 0.0), 0.37, 0.30, 0.40), flat(b + 1, Vec3::ZERO, v(0.0, 0.50, 0.0), 0.30, 0.06, 0.40)],
                0.20,
                0.022,
            ));
        }
        // 6 headset band, 7 cups, 8 mic
        skins.push(skin(6, vec![Prim { bone: CUP, shape: Shape::Ring { c: v(0.0, 0.10, 0.08), r: 1.04, t: 0.058, axis: 2, half: 88.0 * D } }], 0.01, 0.022));
        skins.push(skin(
            7,
            [1.0f32, -1.0]
                .iter()
                .flat_map(|s| [ell(CUP, v(s * 0.99, 0.10, 0.10), v(0.12, 0.31, 0.27)), ell(CUP, v(s * 1.08, 0.10, 0.10), v(0.12, 0.27, 0.23))])
                .collect(),
            0.06,
            0.024,
        ));
        let boom: Vec<Vec3> = (0..=10)
            .map(|i| {
                let t = i as f32 / 10.0;
                let (a, b, c) = (v(-1.03, -0.14, 0.16), v(-0.98, -0.60, 0.55), v(-0.52, -0.56, 0.90));
                a.lerp(b, t).lerp(b.lerp(c, t), t)
            })
            .collect();
        let mut mic = chain(MIC, &boom, 0.036);
        mic.push(cone(MIC, v(-0.56, -0.57, 0.88), v(-0.42, -0.565, 0.96), 0.085, 0.085));
        skins.push(skin(8, mic, 0.0002, 0.02));
        // 9 collar
        skins.push(skin(9, vec![Prim { bone: NECK, shape: Shape::Ring { c: v(0.0, 0.015, 0.02), r: 0.52, t: 0.080, axis: 1, half: 4.0 } }], 0.01, 0.025));

        Dog { skins }
    }

    pub fn solve(&self, p: &Pose) -> Frame {
        let mut b = vec![Affine3A::IDENTITY; TAIL + TAILN];
        b[PEL] = at(p.pel, rot(p.pel_rot));
        let br = 1.0 + 0.022 * p.breath;
        b[SPINE] = b[PEL] * at(Vec3::ZERO, rot(p.spine));
        b[CHEST] = b[SPINE] * at(v(0.0, 0.03, 0.74 * p.len), rot(p.spine * 0.6)) * Affine3A::from_scale(Vec3::splat(br));
        let f = b[CHEST].transform_vector3(Vec3::Z);
        let up = b[CHEST].transform_vector3(Vec3::Y);
        // The bib faces where the chest's front faces, whatever the pitch.
        let fr =
            (v(f.x, 0.0, f.z).normalize_or(Vec3::Z) * f.y.abs().min(0.99).acos().sin().max(0.35) + v(-up.x, 0.0, -up.z) * f.y.max(0.0)).normalize_or(Vec3::Z);
        b[BIB] = along(b[CHEST].translation.into(), Vec3::Y + up * 0.2, fr);
        let np = b[CHEST].transform_point3(v(0.0, 0.20, 0.10));
        let nq = rot(p.neck);
        b[NECK] = at(np, nq);
        let hp = np + nq * v(0.0, 0.88, 0.06);
        b[HEAD] = at(hp, rot(p.head)) * Affine3A::from_scale(v(1.0 + 0.6 * p.sq, 1.0 - p.sq, 1.0 + 0.4 * p.sq));
        for (i, (s, lift)) in [(1.0f32, p.ear_l), (-1.0, p.ear_r)].into_iter().enumerate() {
            let l = lift.clamp(-0.3, 1.15);
            let a0 = (38.0 + (16.0 - 38.0) * l + p.ear_sway * 0.4) * D * s;
            let a1 = (146.0 + (10.0 - 146.0) * l + p.ear_sway) * D * s;
            let fwd = 0.45 * (1.0 - l).max(0.0);
            let d0 = v(a0.sin(), a0.cos(), -0.05 + fwd * 0.3).normalize();
            let d1 = v(a1.sin(), a1.cos(), fwd).normalize();
            let base = v(s * 0.60, 0.70, -0.20);
            let e0 = along(base, d0, v(s * 0.55, 0.0, 1.0));
            // The tip hangs from the end of the first bone.
            let tip = base + d0 * 0.34;
            let z = v(s * 0.70, 0.0, 1.0);
            b[EAR + i * 2] = b[HEAD] * e0;
            b[EAR + i * 2 + 1] = b[HEAD] * along(tip, d1, z);
        }
        b[CUP] = b[HEAD] * at(Vec3::ZERO, rot(v(p.gear.abs() * 0.3, 0.0, p.gear)));
        b[MIC] = b[CUP];
        for i in 0..4 {
            let s = if i % 2 == 0 { 1.0 } else { -1.0 };
            let (par, off, tgt, pitch, (l1, l2)) = match i {
                0 => (CHEST, v(0.29, -0.12, 0.10), p.fl, p.pfl, FORE),
                1 => (CHEST, v(-0.29, -0.12, 0.10), p.fr, p.pfr, FORE),
                2 => (PEL, v(0.27, -0.04, 0.0), p.hl, p.phl, HIND),
                _ => (PEL, v(-0.27, -0.04, 0.0), p.hr, p.phr, HIND),
            };
            let a: Vec3 = b[par].transform_point3(off);
            let pole = if i < 2 { v(p.elbow.x * s, p.elbow.y, p.elbow.z) } else { v(s * p.knee_out, 0.35, 1.0) };
            let (m, e, st) = ik(a, tgt, l1, l2, pole, 1.18);
            let st = Affine3A::from_scale(v(1.0, st, 1.0));
            let k = LEG + i * 3;
            b[k] = along(a, m - a, pole) * st;
            b[k + 1] = along(m, e - m, pole) * st;
            b[k + 2] = at(e, Quat::from_rotation_y(b[PEL].to_scale_rotation_translation().1.to_euler(glam::EulerRot::YXZ).0) * rot(v(pitch, 0.0, 0.0)));
        }
        let (yaw, _, _) = rot(p.pel_rot).to_euler(glam::EulerRot::YXZ);
        let mut pos: Vec3 = b[PEL].transform_point3(v(0.0, 0.16, -0.40));
        for i in 0..TAILN {
            let k = i as f32 / (TAILN - 1) as f32;
            let el = (p.tail.x + p.tail.z * i as f32) * D;
            let az = yaw + (p.tail.y * (0.4 + k) + p.wag * (0.3 + 0.9 * k)) * D;
            let dir = v(-az.sin() * el.cos(), el.sin(), -az.cos() * el.cos());
            b[TAIL + i] = along(pos, dir, v(0.0, 1.0, 0.0) - dir * dir.y + v(0.001, 0.0, 0.0));
            pos += dir * 0.155;
        }
        Frame {
            bones: b,
            face: Face {
                open: p.open,
                happy: p.happy,
                gaze: p.gaze,
                mouth: p.mouth,
                oh: p.oh,
                flat: (p.neck.x > 50.0 && p.open < 0.5) as u8 as f32,
                ears: Vec2::new(p.ear_l, p.ear_r),
                mic: p.mic,
                busy: p.busy,
                ..Default::default()
            },
        }
    }
}

impl Character for Dog {
    fn skins(&self) -> &[Skin] {
        &self.skins
    }
    fn span(&self) -> f32 {
        4.60
    }
    fn gl_lines(&self) -> (&'static str, &'static str) {
        (
            "vec3 O=vec3(243.,156.,31.)/255.,D=vec3(217.,135.,24.)/255.,K=vec3(52.,53.,59.)/255.;if(ib==2&&ia==2&&eq(n,K)&&eq(f,K))ok=false;if(ib>=6||ia>=6||eq(n,O)||eq(f,O))ok=false;",
            "return c.r>.6&&c.b<.45;",
        )
    }
    fn gl_attr(&self, id: u8) -> Vec<Ref> {
        match id {
            1 => std::iter::once(Ref::Inv(BIB)).chain((0..4).map(|i| Ref::Inv(LEG + i * 3 + 2))).collect(),
            4 => vec![Ref::Inv(EAR + 1)],
            5 => vec![Ref::Inv(EAR + 3)],
            2 => vec![Ref::Inv(HEAD)],
            7 | 8 => vec![Ref::Inv(CUP)],
            _ => vec![],
        }
    }
    fn gl_shade(&self, id: u8) -> String {
        const COL: &str = "vec3 FUR=c8(52.,53.,59.),LINE=c8(24.,24.,28.),CREAM=c8(245.,242.,234.),ORANGE=c8(243.,156.,31.),DEEP=c8(217.,135.,24.),INNER=c8(91.,90.,97.),TONGUE=c8(244.,112.,108.);";
        let body = match id {
            1 => "float e=1e9;for(int i=0;i<4;i++){vec3 q=inv(A+3+i*3,p);e=min(e,max(length(q-vec3(0,-.04,.10))-.32,q.y-.10+q.z*.12));}if(e<0.)return CREAM;
 vec3 q=inv(A,p);if(q.z>0.){const vec2 B[8]=vec2[8](vec2(-.1,.9),vec2(.5,.9),vec2(.52,.06),vec2(.4,.12),vec2(.34,-.2),vec2(.22,-.13),vec2(0,-.58),vec2(-.1,-.58));vec2 w=vec2(abs(q.x),q.y);bool in_=false;
 for(int i=0,j=7;i<8;j=i++){vec2 a=B[i],b=B[j];if((a.y>w.y)!=(b.y>w.y)&&w.x<(b.x-a.x)*(w.y-a.y)/(b.y-a.y)+a.x)in_=!in_;}
 if(in_)return CREAM;}return FUR;"
                .to_string(),
            2 => {
                format!(
                    "vec3 q=inv(A,p);if(q.z<0.)return FUR;vec3 c=FUR;float x=q.x,y=q.y;
 if(length(vec2(x/.46,(y+.39)/.44))<1.)c=CREAM;else if(y<=1.&&y>=-.2){{float w;
 #define S(a,b,wa,wb) mix(wa,wb,smoothstep(0.,1.,(a-y)/(a-b)))
 w=y>.8?S(1.,.8,.23,.215):y>.45?S(.8,.45,.215,.13):y>.25?S(.45,.25,.13,.14):y>.05?S(.25,.05,.14,.19):y>-.08?S(.05,-.08,.19,.28):S(-.08,-.2,.28,.41);if(abs(x)<w)c=CREAM;}}
 float sd=x<0.?-1.:1.;vec3 e=vec3({:?}*sd,{:?},{:?}),n=normalize(e*vec3(.9,.5,1.)),r=q-e;
 if(dot(r,r)<=.24){{vec3 tx=normalize(cross(vec3(0,1,0),n)),ty=cross(n,tx);vec2 u=vec2(dot(r,tx),dot(r,ty))/{:?};
 if(open<.30||happy>.5){{float d=happy>.5?arc(u,vec2(0,-.08),.155,90.*D,68.*D):arc(u,vec2(0,.08),.16,-90.*D,60.*D);if(d<.043)c=LINE;}}
 else{{vec2 o=vec2(u.x,u.y*.94);bool wide=open>.95;float m=min(open,1.),lid=-.10+.30*m-u.x*u.x*1.8*m-u.x*sd*(1.-m)*.7;
 float ed=wide?arc(o,vec2(0),.196,(90.+12.*sd)*D,62.*D):length(o)<.222?abs(u.y-lid):1.;
 if(ed<.026)c=LINE;else if(length(o)<.200&&(wide||u.y<lid)&&u.y>-.235-u.x*u.x*1.5){{c=CREAM;vec2 g=vec2(-.030*sd,.006)+gaze*.030;
 if(length(vec2(u.x-g.x,(u.y-g.y)*.94))<.176){{c=LINE;if(length(u-g-vec2(.058,.070))<.060||length(u-g-vec2(-.062,-.075))<.026)c=CREAM;}}}}}}}}
 vec2 P2=vec2(x,y),m=vec2(abs(x),y);
 if(oh>.5){{if(y>-.7&&length(P2-vec2(0,-.48))<.055)c=LINE;return c;}}
 const float top=-.44;
 if(mouth>.05){{float h=.32*mouth,yy=y-top+.02,lip=top+.045-sqrt(max(.0169-(m.x-.13)*(m.x-.13),0.));
 if(y<lip&&length(vec2(x/.215,(yy+.06)/h))<1.){{c=LINE;if(length(vec2(x/.13,(yy+h*1.02)/(h*.50)))<1.)c=TONGUE;}}}}
 float d=min(arc(m,vec2(.13,top+.045),.13,-82.*D,88.*D),seg(P2,vec2(0,-.28),vec2(0,top+.02)));if(d<.027)c=LINE;return c;",
                    0.46, 0.05, 0.6453729, 1.0
                )
            }
            3 => "return LINE;".into(),
            4 | 5 => format!(
                "float l=F2.{};if(l>.55){{vec3 q=inv(A,p);if(q.z>0.&&q.y>-.55&&abs(q.x)<.19*(1.-pow(clamp((q.y+.55)/.90,0.,1.),2.2))*min((l-.55)/.3,1.))return INNER;}}return FUR;",
                if id == 4 { "x" } else { "y" }
            ),
            // The headset carries the state: a mark runs round the cups while it is busy.
            7 => "vec3 q=inv(A,p);if(abs(q.x)<1.045)return DEEP;if(F2.w>0.){vec2 r=vec2((q.y-.1)/.27,(q.z-.1)/.23);float a=mod(atan(r.x,r.y)/6.2831853-F2.w,1.);if(length(r)>.42&&length(r)<.86&&a>.12&&a<.62)return CREAM;}return ORANGE;".into(),
            8 => "vec3 q=inv(A,p);if(F2.z>0.&&length(q-vec3(-.49,-.567,.92))<.17)return mix(ORANGE,vec3(1,.98,.80),F2.z);return ORANGE;".into(),
            _ => "return ORANGE;".into(),
        };
        format!("{COL}\n{body}")
    }
    fn style(&self) -> Style {
        Style { sticker: CREAM, sticker_w: 0.085, line_w: 0.034, line_min: 0.05, stroke_w: 0.030 }
    }
}
