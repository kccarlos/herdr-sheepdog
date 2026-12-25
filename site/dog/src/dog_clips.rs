//! The dog's poses, and the moves that are the same every time.
use crate::dog::*;
use crate::rig::*;

pub fn stand() -> Pose {
    Pose::default()
}
pub fn sit() -> Pose {
    Pose {
        pel: v(0.0, 0.46, -0.50),
        pel_rot: v(-46.0, 0.0, 0.0),
        spine: v(-8.0, 0.0, 0.0),
        neck: v(4.0, 0.0, 0.0),
        head: v(-4.0, 0.0, 0.0),
        tail: v(4.0, 0.0, 13.0),
        fl: v(0.25, 0.13, 0.44),
        fr: v(-0.25, 0.13, 0.44),
        hl: v(0.62, 0.13, -0.02),
        hr: v(-0.62, 0.13, -0.02),
        knee_out: 0.55,
        ..Default::default()
    }
}
pub fn lie() -> Pose {
    Pose {
        pel: v(0.0, 0.70, -0.90),
        pel_rot: v(17.0, 0.0, 0.0),
        neck: v(63.0, 0.0, 0.0),
        head: v(4.0, 0.0, 0.0),
        tail: v(-62.0, 118.0, 8.5),
        fl: v(0.50, 0.13, 0.72),
        fr: v(-0.50, 0.13, 0.72),
        hl: v(0.62, 0.13, -0.62),
        hr: v(-0.62, 0.13, -0.62),
        knee_out: 0.8,
        elbow: v(0.8, 0.0, -0.6),
        open: 0.0,
        ..Default::default()
    }
}

/// One foot of a gait: (z, height, pitch). `duty` is the share of the cycle on the ground.
fn foot(ph: f32, duty: f32, front: f32, back: f32, lift: f32) -> (f32, f32, f32) {
    let ph = ph.rem_euclid(1.0);
    if ph < duty {
        (front + (back - front) * ph / duty, 0.0, 0.0)
    } else {
        let s = (ph - duty) / (1.0 - duty);
        let e = smooth(s);
        (back + (front - back) * e, lift * (s * std::f32::consts::PI).sin(), 42.0 * (1.0 - s) * (s * 6.0).min(1.0) - 14.0 * s * (1.0 - s) * 4.0 * s)
    }
}

/// Walk at s = 0, gallop at s = 1, and every pace between them. The four feet keep one
/// clock, so a change of pace never changes which paw is down.
pub fn gait(t: f32, s: f32) -> Pose {
    let c = |n: f32, o: f32| ((t - o) * n * TAU).cos();
    let m = |a: f32, b: f32| a + (b - a) * s;
    let (w, r) = (1.0 - s, s);
    let mut p = stand();
    let f = |ph: f32, x: f32, z: f32| {
        let (dz, h, a) = foot(t + ph, m(0.60, 0.34), m(0.30, 0.60), m(-0.28, -0.60), m(0.22, 0.50));
        (v(x, 0.13 + h, z + dz), a * m(1.0, 1.35))
    };
    (p.hl, p.phl) = f(0.0, m(0.27, 0.25), m(-0.60, -0.50));
    (p.hr, p.phr) = f(m(0.5, 0.09), m(-0.27, -0.25), m(-0.60, -0.50));
    (p.fl, p.pfl) = f(m(0.75, 0.56), m(0.25, 0.22), m(0.32, 0.30));
    (p.fr, p.pfr) = f(m(0.25, 0.46), m(-0.25, -0.22), m(0.32, 0.30));
    // Walk: two bobs a cycle, hips and shoulders swinging against each other.
    // Gallop: gathers into a ball near t = 0, is longest near t = 0.47.
    let ball = c(1.0, 0.97);
    p.pel.y += w * 0.034 * c(2.0, 0.10) + r * (0.03 + 0.15 * c(1.0, 0.80));
    p.pel.z += r * 0.07 * c(1.0, 0.45);
    p.pel_rot = v(w * 2.0 * c(2.0, 0.22) + r * 18.0 * c(1.0, 0.68), w * 6.0 * c(1.0, 0.25), w * 4.5 * c(1.0, 0.30));
    p.spine = v(r * 19.0 * ball, w * -9.0 * c(1.0, 0.25), 0.0);
    p.len = 1.0 - r * (0.33 * ball + 0.0) + w * 0.03 * c(2.0, 0.0);
    p.neck = v(m(17.0, 34.0) + w * 3.5 * c(2.0, 0.20) - r * 13.0 * c(1.0, 0.02), 0.0, w * 3.0 * c(1.0, 0.40));
    p.head = v(-w * 2.5 * c(2.0, 0.32) - r * (3.0 + 8.0 * c(1.0, 0.70)), w * 2.5 * c(1.0, 0.35), w * 5.0 * c(1.0, 0.42));
    // Ears and tail follow late.
    let up = c(1.0, 0.17);
    p.ear_l = w * 0.05 * c(2.0, 0.40) + r * (0.30 + 0.40 * up);
    p.ear_r = w * 0.05 * c(2.0, 0.40) + r * (0.30 + 0.40 * c(1.0, 0.22));
    p.ear_sway = w * 13.0 * c(2.0, 0.36) + r * 16.0 * c(1.0, 0.24);
    p.wag = w * 24.0 * c(1.0, 0.40) + r * 6.0 * c(1.0, 0.2);
    p.tail = v(m(44.0, 22.0) + w * 4.0 * c(2.0, 0.3) + r * 34.0 * c(1.0, 0.18), 0.0, m(9.0, 5.0) - r * 9.0 * c(1.0, 0.42));
    p.sq = w * 0.018 * c(2.0, 0.38) + r * 0.06 * c(1.0, 0.36);
    p.mouth = 0.70 * r;
    p.breath = r * 1.5 * ball;
    p
}

/// Two hops of joy, over t = 0..1.
pub fn celebrate(t: f32) -> Pose {
    let w = |n: f32, o: f32| ((t * n + o) * TAU).sin();
    // Two hops a cycle: down, up with the paws, float, land soft.
    let h = (t * 2.0).rem_euclid(1.0);
    let air = if h > 0.22 && h < 0.80 {
        let x = (h - 0.22) / 0.58;
        4.0 * x * (1.0 - x)
    } else {
        0.0
    };
    let squat = hold(h, 0.0, 0.12, 0.14, 0.26) + 0.8 * hold(h, 0.76, 0.86, 0.90, 1.0);
    let u = ((h - 0.40) * TAU).cos();
    let late = ((h - 0.62) * TAU).cos();
    let c = w(1.0, 0.0);
    let y = 0.34 * air;
    Pose {
        pel: v(0.05 * c, 0.50 + y - 0.13 * squat, -0.22),
        pel_rot: v(-70.0, 0.0, 6.0 * c),
        spine: v(-9.0 + 8.0 * squat, 0.0, 3.0 * c),
        len: 1.0 + 0.10 * air - 0.13 * squat,
        neck: v(1.0 + 5.0 * squat, 0.0, 4.0 * c),
        head: v(-8.0 - 6.0 * air + 8.0 * squat, 0.0, 10.0 * w(1.0, -0.07)),
        sq: 0.07 * squat - 0.035 * air,
        ear_l: 0.25 - 0.40 * u + 0.2 * squat,
        ear_r: 0.25 - 0.40 * late,
        ear_sway: 16.0 * late,
        tail: v(8.0, 0.0, 12.0),
        wag: 38.0 * w(5.0, 0.0),
        fl: v(1.0, 1.32 + y + 0.24 * u, 0.42 + 0.10 * late),
        fr: v(-1.0, 1.32 + y + 0.24 * ((h - 0.46) * TAU).cos(), 0.42 + 0.10 * late),
        pfl: -80.0 + 22.0 * late,
        pfr: -80.0 + 22.0 * late,
        elbow: v(0.4, -1.0, 0.0),
        hl: v(0.50, 0.15 + 0.85 * y, 0.44),
        hr: v(-0.50, 0.15 + 0.85 * y, 0.44),
        phl: -25.0 + 40.0 * air,
        phr: -25.0 + 40.0 * air,
        knee_out: 0.7,
        breath: u,
        happy: 1.0,
        mouth: 0.80 + 0.20 * air,
        ..Default::default()
    }
}
/// Digs in at t = 0 and stands at t = 1.
pub fn brake(t: f32) -> Pose {
    // Front paws dig in, the rump drops and slides under, ears fly past, then it rocks back.
    let dig = spring(t, 0.0, 0.10);
    let back = spring(t, 0.46, 0.13);
    let k = dig - back;
    let mut p = gait(0.45, 1.0).mix(&stand(), ramp(t, 0.0, 0.12));
    p.pel = v(0.0, 0.97 - 0.30 * k, -0.55 - 0.10 * k);
    p.pel_rot = v(-17.0 * k, 0.0, 0.0);
    p.spine = v(8.0 * k, 0.0, 0.0);
    p.len = 1.0 - 0.13 * k;
    p.fl = v(0.30, 0.13, 0.32 + 0.44 * k);
    p.fr = v(-0.30, 0.13, 0.32 + 0.36 * k);
    p.hl = v(0.33, 0.13, -0.62 + 0.24 * k);
    p.hr = v(-0.33, 0.13, -0.62 + 0.14 * k);
    p.pfl = -16.0 * k;
    p.pfr = -16.0 * k;
    let nod = go(t, 0.02, 0.26, 0.09);
    p.neck = v(18.0 + 20.0 * nod - 6.0 * k, 0.0, 0.0);
    p.head = v(11.0 * nod - 5.0 * back, 0.0, 0.0);
    let flop = go(t, 0.03, 0.40, 0.10);
    p.ear_l = 0.85 * flop;
    p.ear_r = 0.95 * go(t, 0.05, 0.43, 0.10);
    p.ear_sway = -20.0 * flop;
    p.tail = v(35.0 + 22.0 * k, 0.0, 9.0 + 1.0 * k);
    p.sq = 0.07 * nod;
    p.open = 1.0 - 0.85 * hold(t, 0.03, 0.10, 0.28, 0.40);
    p.mouth = 0.5 * (1.0 - ramp(t, 0.3, 0.6));
    p
}
