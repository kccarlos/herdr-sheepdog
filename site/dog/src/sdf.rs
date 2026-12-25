//! Shapes hung on bones and blended into one smooth skin.
use glam::{Affine3A, Vec3};

#[derive(Clone, Debug)]
pub enum Shape {
    /// Round cone from a to b.
    Cone {
        a: Vec3,
        b: Vec3,
        ra: f32,
        rb: f32,
    },
    Ellipsoid {
        c: Vec3,
        r: Vec3,
    },
    /// Tube of radius `t` bent into a circle of radius `r` around c. `axis` 2: the
    /// circle stands in xy; 1: it lies in xz. `half` is the arc kept either side of
    /// the top (or the front), in radians.
    Ring {
        c: Vec3,
        r: f32,
        t: f32,
        axis: u8,
        half: f32,
    },
    /// Round cone squashed along local z by `s` (ears, hands).
    Flat {
        a: Vec3,
        b: Vec3,
        ra: f32,
        rb: f32,
        s: f32,
    },
}

#[derive(Clone, Debug)]
pub struct Prim {
    pub bone: usize,
    pub shape: Shape,
}

/// One skin: a core, and limbs that blend into the core but never into each other.
#[derive(Clone)]
pub struct Skin {
    pub id: u8,
    pub core: Vec<Prim>,
    pub limbs: Vec<Vec<Prim>>,
    pub k: f32,
    pub k_limb: f32,
    /// Room round the box for what the blends add.
    pub pad: f32,
    /// This skin is a band round these shapes, between two planes
    /// (the shapes, normal, a point, half the gap).
    pub slab: Option<(Vec<Prim>, Vec3, Vec3, f32)>,
}

impl Shape {
    fn bounds(&self) -> (Vec3, Vec3) {
        match self {
            Shape::Cone { a, b, ra, rb } | Shape::Flat { a, b, ra, rb, .. } => {
                ((*a - Vec3::splat(*ra)).min(*b - Vec3::splat(*rb)), (*a + Vec3::splat(*ra)).max(*b + Vec3::splat(*rb)))
            }
            Shape::Ellipsoid { c, r } => (*c - *r, *c + *r),
            Shape::Ring { c, r, t, .. } => (*c - Vec3::splat(r + t), *c + Vec3::splat(r + t)),
        }
    }
}

impl Skin {
    /// The box round the posed skin, with room for the blends.
    pub fn extent(&self, bones: &[Affine3A]) -> (Vec3, Vec3) {
        let (mut lo, mut hi) = (Vec3::splat(1e9), Vec3::splat(-1e9));
        for p in self.core.iter().chain(self.limbs.iter().flatten()) {
            let (a, b) = p.shape.bounds();
            for i in 0..8 {
                let c = Vec3::new(if i & 1 == 0 { a.x } else { b.x }, if i & 2 == 0 { a.y } else { b.y }, if i & 4 == 0 { a.z } else { b.z });
                let w = bones[p.bone].transform_point3(c);
                lo = lo.min(w);
                hi = hi.max(w);
            }
        }
        let pad = Vec3::splat(self.pad);
        (lo - pad, hi + pad)
    }
    pub fn bounds(&self, v: &[Prim], bones: &[Affine3A]) -> (Vec3, Vec3) {
        let (mut lo, mut hi) = (Vec3::splat(1e9), Vec3::splat(-1e9));
        for p in v {
            let (a, b) = p.shape.bounds();
            let m = bones[p.bone];
            let c = m.transform_point3((a + b) * 0.5);
            let e = (b - a) * 0.5;
            let r = Vec3::from(m.matrix3.abs() * glam::Vec3A::from(e));
            lo = lo.min(c - r);
            hi = hi.max(c + r);
        }
        (lo, hi)
    }
}
