//! Bones, inverse kinematics and small maths.
use crate::sdf::{Prim, Shape, Skin};
use glam::{Affine3A, EulerRot, Mat3A, Quat, Vec2, Vec3};

pub const fn v(x: f32, y: f32, z: f32) -> Vec3 {
    Vec3::new(x, y, z)
}
pub const D: f32 = std::f32::consts::PI / 180.0;
pub const TAU: f32 = std::f32::consts::TAU;

pub trait Lerp: Clone {
    fn mix(&self, o: &Self, t: f32) -> Self;
    /// self + o * k
    fn plus(&self, o: &Self, k: f32) -> Self;
}
impl Lerp for f32 {
    fn mix(&self, o: &f32, t: f32) -> f32 {
        self + (o - self) * t
    }
    fn plus(&self, o: &f32, k: f32) -> f32 {
        *self + *o * k
    }
}
impl Lerp for Vec3 {
    fn mix(&self, o: &Vec3, t: f32) -> Vec3 {
        self.lerp(*o, t)
    }
    fn plus(&self, o: &Vec3, k: f32) -> Vec3 {
        *self + *o * k
    }
}
impl Lerp for Vec2 {
    fn mix(&self, o: &Vec2, t: f32) -> Vec2 {
        self.lerp(*o, t)
    }
    fn plus(&self, o: &Vec2, k: f32) -> Vec2 {
        *self + *o * k
    }
}

#[macro_export]
macro_rules! pose {
    ($(#[$m:meta])* $n:ident { $($f:ident : $t:ty = $d:expr,)* }) => {
        $(#[$m])*
        #[derive(Clone, Debug)]
        pub struct $n { $(pub $f: $t,)* }
        impl Default for $n { fn default() -> Self { $n { $($f: $d,)* } } }
        impl $crate::rig::Lerp for $n {
            fn mix(&self, o: &Self, t: f32) -> Self { $n { $($f: self.$f.mix(&o.$f, t),)* } }
            fn plus(&self, o: &Self, k: f32) -> Self { $n { $($f: self.$f.plus(&o.$f, k),)* } }
        }
    };
}

/// Pitch (nose down is +), yaw (towards the figure's left is +), roll, in degrees.
pub fn rot(e: Vec3) -> Quat {
    Quat::from_euler(EulerRot::YXZ, e.y * D, e.x * D, e.z * D)
}
pub fn at(p: Vec3, q: Quat) -> Affine3A {
    Affine3A::from_rotation_translation(q, p)
}
/// A frame at `p` whose y axis runs along `dir`, with z as close to `hint` as it can be.
pub fn along(p: Vec3, dir: Vec3, hint: Vec3) -> Affine3A {
    let y = dir.normalize_or(Vec3::Y);
    let mut z = hint - y * hint.dot(y);
    if z.length_squared() < 1e-6 {
        z = y.any_orthogonal_vector();
    }
    let z = z.normalize();
    let x = y.cross(z);
    Affine3A::from_mat3_translation(Mat3A::from_cols(x.into(), y.into(), z.into()).into(), p)
}
/// Middle joint of a two-bone limb, the end it can actually reach, and how far the
/// bones stretched to get there (`give` is the most they may, 1.0 for not at all).
pub fn ik(a: Vec3, b: Vec3, l1: f32, l2: f32, pole: Vec3, give: f32) -> (Vec3, Vec3, f32) {
    let st = ((b - a).length() / ((l1 + l2) * 0.985)).clamp(1.0, give);
    let (l1, l2) = (l1 * st, l2 * st);
    let ab = b - a;
    let d = ab.length().clamp((l1 - l2).abs() + 0.02, (l1 + l2) * 0.998);
    let n = ab.normalize_or(Vec3::NEG_Y);
    let x = (l1 * l1 - l2 * l2 + d * d) / (2.0 * d);
    let h = (l1 * l1 - x * x).max(0.0).sqrt();
    let side = (pole - n * pole.dot(n)).normalize_or(n.any_orthogonal_vector());
    (a + n * x + side * h, a + n * d, st)
}

/// How far the head turns back towards the viewer, in degrees, for a figure seen at
/// `view`. Drawings cheat this way so the face stays readable.
pub fn cheat(view: f32, share: f32) -> f32 {
    let y = (view + 180.0).rem_euclid(360.0) - 180.0;
    -y * share * (1.0 - ramp(y.abs(), 95.0, 150.0))
}

#[derive(Clone, Default, Debug)]
pub struct Face {
    pub open: f32,
    pub happy: f32,
    pub gaze: Vec2,
    pub mouth: f32,
    pub oh: f32,
    pub brow: f32,
    pub flat: f32,
    pub ears: Vec2,
    /// Lights on the headset or the headband: the mic tip, and a mark running round while busy.
    pub mic: f32,
    pub busy: f32,
}

pub type Rgb = [u8; 3];

/// Lines round the figure and where its parts overlap, in units.
pub struct Style {
    pub sticker: Rgb,
    pub sticker_w: f32,
    pub line_w: f32,
    /// Smallest step in depth that earns a contour.
    pub line_min: f32,
    /// The dark line inside the sticker's edge.
    pub stroke_w: f32,
}

pub struct Frame {
    pub bones: Vec<Affine3A>,
    pub face: Face,
}

pub trait Character: Sync {
    fn skins(&self) -> &[Skin];
    fn style(&self) -> Style;
    fn span(&self) -> f32;
    /// For the browser: the colour function of a skin in GLSL, and what it reads.
    fn gl_shade(&self, skin: u8) -> String;
    fn gl_attr(&self, skin: u8) -> Vec<Ref>;
    /// The contour rule (sets `ok` and `c` from ids `ib` near, `ia` far, colours `n`, `f`, step `dz`),
    /// and the test for colours that no line may cover.
    fn gl_lines(&self) -> (&'static str, &'static str);
}

/// A bone frame handed to the browser's shader.
pub enum Ref {
    Inv(usize),
}

pub fn cone(bone: usize, a: Vec3, b: Vec3, ra: f32, rb: f32) -> Prim {
    Prim { bone, shape: Shape::Cone { a, b, ra, rb } }
}
pub fn ell(bone: usize, c: Vec3, r: Vec3) -> Prim {
    Prim { bone, shape: Shape::Ellipsoid { c, r } }
}
pub fn flat(bone: usize, a: Vec3, b: Vec3, ra: f32, rb: f32, s: f32) -> Prim {
    Prim { bone, shape: Shape::Flat { a, b, ra, rb, s } }
}
pub fn chain(bone: usize, pts: &[Vec3], r: f32) -> Vec<Prim> {
    pts.windows(2).map(|w| cone(bone, w[0], w[1], r, r)).collect()
}
pub fn skin(id: u8, core: Vec<Prim>, k: f32, cell: f32) -> Skin {
    Skin { id, core, limbs: vec![], k, k_limb: 0.1, pad: cell * 2.0 + 0.03, slab: None }
}

pub fn smooth(t: f32) -> f32 {
    let t = t.clamp(0.0, 1.0);
    t * t * (3.0 - 2.0 * t)
}
/// 0 before a, 1 after b, eased.
pub fn ramp(t: f32, a: f32, b: f32) -> f32 {
    smooth((t - a) / (b - a))
}
/// Rises over a..b, holds, falls over c..d.
pub fn hold(t: f32, a: f32, b: f32, c: f32, d: f32) -> f32 {
    ramp(t, a, b) * (1.0 - ramp(t, c, d))
}
/// Steps to 1 from `a` on, overshoots and settles; `d` is the time to the first arrival.
pub fn spring(t: f32, a: f32, d: f32) -> f32 {
    if t <= a {
        return 0.0;
    }
    let x = (t - a) / d;
    1.0 - (-1.9 * x).exp() * ((1.75 * x).cos() + 0.35 * (1.75 * x).sin())
}
/// A springy move out at `a` and back at `b`.
pub fn go(t: f32, a: f32, b: f32, d: f32) -> f32 {
    spring(t, a, d) - spring(t, b, d)
}
