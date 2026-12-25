//! The sheepdog, alive: it sees, then turns its head, then goes.
use crate::dog::*;
use crate::dog_clips::{brake, celebrate, gait, lie, sit, stand};
use crate::live::*;
use crate::rig::*;
use glam::Vec2;
use std::f32::consts::PI;

#[derive(Clone, Copy, PartialEq, Debug)]
pub enum M {
    Sit,
    Crouch,
    Stalk,
    Go,
    Brake,
    Stand,
    Step,
    Shuffle,
    Drowse,
    Sleep,
    Wake,
    Stretch,
    Paw,
    Bark,
    Leap,
    Pounce,
    Shake,
    Pet,
    Hop,
}
use M::*;

pub struct DogLive {
    dog: Dog,
    pub m: M,
    pub t: f32,
    clock: f32,
    pub pos: Vec2,
    pub th: f32,
    om: f32,
    pub v: f32,
    pace: f32,
    ph: f32,
    pub look: Gaze,
    rng: Rng,
    // What is left of the pose it was in when the mode changed.
    last: Pose,
    off: Pose,
    off_t: f32,
    off_d: f32,
    ear: Bob,
    perk: [Bob; 2],
    perk_to: [f32; 2],
    tail: Bob,
    lean: Bob,
    squash: Bob,
    gear: Bob,
    pub(crate) glad: f32,
    wag: f32,
    breath: f32,
    puffed: f32,
    // The way it turns in place: from, to, for how long.
    turn: (f32, f32, f32),
    stay: f32,
    seat: f32,
    pub(crate) wait: f32,
    fidget: (u8, f32, f32),
    glance: Option<(Vec2, f32)>,
    taps: u8,
    tap_at: f32,
    paw: f32,
    called: bool,
    pub(crate) held: bool,
    // Reversals of the pointer, for a good shake.
    wild: Vec<f32>,
    dir: f32,
    far_x: f32,
    back: bool,
    puff: Vec2,
    /// How long since it last ran.
    idle: f32,
    spot: f32,
    leap: (Vec2, Vec2),
    air: f32,
    /// On a perch, off the ground it may run on.
    perched: bool,
    mood: Mood,
}

fn s(t: f32, a: f32, b: f32) -> f32 {
    ramp(t, a, b)
}
/// Straight from a to b: for the blow itself, which has no time to ease.
fn cut(t: f32, a: f32, b: f32) -> f32 {
    ((t - a) / (b - a)).clamp(0.0, 1.0)
}

fn crouch() -> Pose {
    Pose {
        pel: v(0.0, 0.70, -0.68),
        pel_rot: v(3.0, 0.0, 0.0),
        neck: v(44.0, 0.0, 0.0),
        head: v(-6.0, 0.0, 0.0),
        len: 0.84,
        ear_sway: 8.0,
        tail: v(6.0, 0.0, 6.0),
        sq: 0.05,
        fl: v(0.30, 0.13, 0.22),
        fr: v(-0.30, 0.13, 0.30),
        ..stand()
    }
}
/// The border collie's eye: low, level and very still in the head.
pub(crate) fn stalk(ph: f32) -> Pose {
    let mut p = gait(ph, 0.0);
    p.pel.y -= 0.20;
    p.pel_rot.x += 5.0;
    p.neck = v(66.0, 0.0, 0.0);
    p.head = v(-4.0, 0.0, 0.0);
    p.ear_l = 0.28;
    p.ear_r = 0.28;
    p.tail = v(-38.0, 0.0, 7.0);
    p.wag *= 0.2;
    p.len = 1.04;
    p
}
/// Lids sink, the head nods, it catches itself, gives in, and lies down paws first.
fn drowse(t: f32) -> Pose {
    let mut p = sit();
    let sleepy = 0.60 * s(t, 0.0, 0.6) - 0.42 * s(t, 1.52, 1.62) + 0.45 * s(t, 1.85, 2.4);
    let nod = s(t, 0.35, 1.48) - spring(t, 1.50, 0.13) + 0.35 * s(t, 2.1, 2.7);
    p.open = 1.0 - sleepy;
    p.head.x += 17.0 * nod;
    p.neck.x += 10.0 * nod;
    p.sq += 0.03 * nod;
    p.ear_l += 0.5 * go(t, 1.52, 1.72, 0.06);
    p.ear_r += 0.5 * go(t, 1.54, 1.76, 0.06);
    let q = p.clone();
    p = p.mix(&lie(), s(t, 2.8, 4.2));
    let (a, b) = (s(t, 2.7, 3.3), s(t, 3.05, 3.65));
    p.fl = q.fl.lerp(lie().fl, a) + v(0.0, 0.10, 0.0) * (a * PI).sin();
    p.fr = q.fr.lerp(lie().fr, b) + v(0.0, 0.10, 0.0) * (b * PI).sin();
    p.neck.x -= 22.0 * hold(t, 3.4, 4.0, 4.2, 4.85);
    p.open = (q.open * (1.0 - s(t, 4.2, 4.8))).max(if t < 4.7 { 0.32 } else { 0.0 });
    p
}
const DROWSE: f32 = 4.8;

/// From a sit: rock back with the paw up, dab, hold it there, take it back.
fn paw(t: f32, side: f32) -> (Pose, f32) {
    let base = sit();
    let mut ready = sit();
    ready.ear_l = 0.45;
    ready.ear_r = 0.45;
    ready.sq = -0.03;
    let wind = Pose {
        pel: v(0.0, 0.44, -0.62),
        pel_rot: v(-56.0, 0.0, 0.0),
        neck: v(-6.0, 0.0, 0.0),
        head: v(-9.0, 0.0, 8.0),
        fr: v(-0.38, 1.02, 0.52),
        pfr: -70.0,
        len: 0.92,
        ear_l: 0.6,
        ear_r: 0.7,
        sq: 0.03,
        elbow: v(0.6, 0.0, -0.8),
        ..sit()
    };
    let hit = Pose {
        pel: v(0.0, 0.56, -0.40),
        pel_rot: v(-28.0, 0.0, 0.0),
        neck: v(24.0, 0.0, 0.0),
        head: v(6.0, 0.0, -6.0),
        fr: v(-0.30, 0.62, 1.42),
        pfr: -30.0,
        len: 1.16,
        ear_l: 0.0,
        ear_r: 0.0,
        ear_sway: -16.0,
        sq: 0.05,
        elbow: v(0.2, 0.0, -1.0),
        ..sit()
    };
    let p = base.mix(&ready, s(t, 0.0, 0.06)).mix(&wind, s(t, 0.07, 0.21)).mix(&hit, cut(t, 0.24, 0.275)).mix(&base, spring(t, 0.41, 0.26));
    (if side > 0.0 { mirror(&p) } else { p }, 1.0)
}
fn mirror(p: &Pose) -> Pose {
    let m = |a: glam::Vec3| v(-a.x, a.y, a.z);
    let r = |a: glam::Vec3| v(a.x, -a.y, -a.z);
    Pose {
        fl: m(p.fr),
        fr: m(p.fl),
        hl: m(p.hr),
        hr: m(p.hl),
        pfl: p.pfr,
        pfr: p.pfl,
        phl: p.phr,
        phr: p.phl,
        ear_l: p.ear_r,
        ear_r: p.ear_l,
        neck: r(p.neck),
        head: r(p.head),
        pel_rot: r(p.pel_rot),
        spine: r(p.spine),
        wag: -p.wag,
        gaze: Vec2::new(-p.gaze.x, p.gaze.y),
        ..p.clone()
    }
}
/// Two barks, each a dip, a snap and a bounce.
fn bark(t: f32) -> Pose {
    let mut p = sit();
    for (at, k) in [(0.0, 1.0), (0.42, 0.8)] {
        let u = t - at;
        let dip = hold(u, 0.0, 0.10, 0.12, 0.15) * k;
        let out = cut(u, 0.12, 0.155) * (1.0 - spring(u, 0.26, 0.10)) * k;
        p.neck.x += 10.0 * dip - 8.0 * out;
        p.head.x += 13.0 * dip - 20.0 * out;
        p.pel_rot.x += -5.0 * dip + 12.0 * out;
        p.len *= 1.0 - 0.07 * dip + 0.10 * out;
        p.mouth += out.max(0.0);
        p.ear_l += 0.55 * out;
        p.ear_r += 0.55 * out;
        p.ear_sway += 12.0 * dip - 14.0 * out;
        p.sq += 0.05 * dip - 0.04 * out;
    }
    p
}
const BOW: f32 = 0.52;
/// Rump up, chest down, a wiggle; then up in the air with both paws.
fn leap(t: f32) -> (Pose, f32) {
    let bow = Pose {
        pel: v(0.0, 1.06, -0.62),
        pel_rot: v(33.0, 0.0, 0.0),
        spine: v(-6.0, 0.0, 0.0),
        neck: v(8.0, 0.0, 0.0),
        head: v(-14.0, 0.0, 0.0),
        fl: v(0.36, 0.13, 0.92),
        fr: v(-0.36, 0.13, 0.92),
        elbow: v(0.4, 0.2, -1.0),
        tail: v(66.0, 0.0, 6.0),
        len: 1.02,
        mouth: 0.6,
        ear_l: 0.3,
        ear_r: 0.3,
        ..stand()
    };
    let mut p = sit().mix(&bow, spring(t, 0.0, 0.12));
    let wig = hold(t, 0.12, 0.18, 0.40, 0.48);
    p.pel_rot.z += 8.0 * wig * (t * 6.5 * TAU).sin();
    p.wag += 46.0 * wig * (t * 6.5 * TAU + 0.8).sin();
    let u = (t - BOW) / 0.70;
    if u > 0.0 {
        // One hop of the celebration: the squat is short, the push is sudden.
        let h = if u < 0.24 { u } else { 0.24 + (u - 0.24) * 1.0 };
        let c = celebrate((h * 0.5).min(0.499));
        p = p.mix(&c, s(u, 0.0, 0.16)).mix(&sit(), spring(u, 0.93, 0.26));
        p.happy = if u < 1.0 { 1.0 } else { 0.0 };
    }
    let a = (u - 0.24) / 0.56;
    (p, if (0.0..1.0).contains(&a) { 0.13 * 4.0 * a * (1.0 - a) } else { 0.0 })
}
/// Up, over, and both paws down on the spot at once.
fn pounce(t: f32) -> (Pose, f32, f32) {
    let up = Pose {
        pel: v(0.0, 1.06, -0.50),
        pel_rot: v(-26.0, 0.0, 0.0),
        neck: v(34.0, 0.0, 0.0),
        head: v(14.0, 0.0, 0.0),
        fl: v(0.25, 1.05, 0.66),
        fr: v(-0.25, 1.05, 0.66),
        pfl: 40.0,
        pfr: 40.0,
        hl: v(0.28, 0.34, -0.86),
        hr: v(-0.28, 0.34, -0.86),
        phl: 40.0,
        phr: 40.0,
        len: 1.08,
        ear_l: 0.8,
        ear_r: 0.8,
        tail: v(50.0, 0.0, 6.0),
        ..stand()
    };
    let down = Pose {
        pel: v(0.0, 0.98, -0.66),
        pel_rot: v(24.0, 0.0, 0.0),
        neck: v(46.0, 0.0, 0.0),
        head: v(26.0, 0.0, 0.0),
        fl: v(0.17, 0.13, 0.86),
        fr: v(-0.17, 0.13, 0.86),
        len: 1.0,
        ear_l: -0.1,
        ear_r: -0.1,
        ear_sway: 18.0,
        sq: 0.08,
        tail: v(58.0, 0.0, 5.0),
        ..stand()
    };
    let p = crouch().mix(&up, s(t, 0.13, 0.22)).mix(&down, cut(t, 0.33, 0.37));
    let a = cut(t, 0.14, 0.37);
    (p, 0.20 * 4.0 * a * (1.0 - a), s(t, 0.12, 0.37))
}
/// From one perch to the next: gathers, springs, reaches for the landing and gives on it.
const GATHER: f32 = 0.17;
fn hop(t: f32, air: f32) -> Pose {
    let up = Pose {
        pel: v(0.0, 1.00, -0.52),
        pel_rot: v(-24.0, 0.0, 0.0),
        neck: v(30.0, 0.0, 0.0),
        head: v(4.0, 0.0, 0.0),
        fl: v(0.25, 1.05, 0.72),
        fr: v(-0.25, 0.95, 0.66),
        pfl: 40.0,
        pfr: 40.0,
        hl: v(0.28, 0.26, -0.98),
        hr: v(-0.28, 0.26, -0.92),
        phl: 46.0,
        phr: 46.0,
        len: 1.12,
        ear_l: 0.1,
        ear_r: 0.1,
        ear_sway: 14.0,
        tail: v(20.0, 0.0, 5.0),
        ..stand()
    };
    let reach = Pose {
        pel: v(0.0, 1.10, -0.58),
        pel_rot: v(18.0, 0.0, 0.0),
        neck: v(16.0, 0.0, 0.0),
        head: v(4.0, 0.0, 0.0),
        fl: v(0.22, 0.24, 0.62),
        fr: v(-0.22, 0.20, 0.70),
        hl: v(0.28, 0.62, -0.60),
        hr: v(-0.28, 0.62, -0.54),
        phl: 30.0,
        phr: 30.0,
        len: 1.02,
        ear_l: 0.95,
        ear_r: 0.95,
        ear_sway: -10.0,
        tail: v(64.0, 0.0, 7.0),
        ..stand()
    };
    let u = t - GATHER;
    crouch()
        .mix(&up, s(u, -0.03, 0.08))
        .mix(&reach, s(u, air * 0.40, air * 0.85))
        .mix(&crouch(), cut(u, air, air + 0.045))
        .mix(&sit(), spring(u, air + 0.08, 0.15))
}
const POUNCE: f32 = 0.95;
/// Wet dog: it starts at the nose and leaves by the tail.
fn shake(t: f32) -> Pose {
    let w = |lag: f32| ((t - lag) * 4.7 * TAU).sin();
    let h = hold(t, 0.12, 0.30, 0.88, 1.10);
    let b = hold(t, 0.26, 0.46, 1.04, 1.24);
    let e = hold(t, 0.44, 0.62, 1.20, 1.44);
    let mut p = stand();
    let set = hold(t, 0.0, 0.12, 1.2, 1.5);
    p.pel.y -= 0.12 * set;
    p.fl.x += 0.12 * set;
    p.fr.x -= 0.12 * set;
    p.hl.x += 0.10 * set;
    p.hr.x -= 0.10 * set;
    p.neck = v(18.0 + 16.0 * set, 0.0, 11.0 * h * w(0.0));
    p.head = v(8.0 * set, 16.0 * h * w(0.05), 36.0 * h * w(0.02));
    p.pel_rot.z = 11.0 * b * w(0.13);
    p.pel_rot.y = 7.0 * b * w(0.16);
    p.pel.x = 0.05 * b * w(0.10);
    p.wag = 52.0 * e * w(0.24);
    p.ear_l = 0.45 * h + 0.45 * h * w(0.10);
    p.ear_r = 0.45 * h - 0.45 * h * w(0.10);
    p.ear_sway = 40.0 * h * w(0.09);
    p.gear = 15.0 * h * w(0.12);
    p.open = 1.0 - s(t, 0.04, 0.12) * (1.0 - s(t, 1.30, 1.40));
    // It ends in a sneeze.
    let sn = hold(t, 1.62, 1.74, 1.76, 1.78);
    let out = cut(t, 1.76, 1.80) * (1.0 - s(t, 1.90, 2.10));
    p.head.x += -14.0 * sn + 24.0 * out;
    p.neck.x += -6.0 * sn + 16.0 * out;
    p.sq += -0.03 * sn + 0.08 * out;
    p.open = p.open.min(1.0 - s(t, 1.66, 1.72) * (1.0 - s(t, 1.96, 2.06)));
    p
}
const SHAKE: f32 = 2.2;
fn stretch(t: f32) -> Pose {
    let bow = Pose {
        pel: v(0.0, 1.04, -0.60),
        pel_rot: v(30.0, 0.0, 0.0),
        spine: v(-10.0, 0.0, 0.0),
        neck: v(-6.0, 0.0, 0.0),
        head: v(-20.0, 0.0, 0.0),
        fl: v(0.34, 0.13, 1.02),
        fr: v(-0.34, 0.13, 1.02),
        elbow: v(0.4, 0.2, -1.0),
        tail: v(52.0, 0.0, 8.0),
        len: 1.12,
        ..stand()
    };
    let mut p = stand().mix(&bow, s(t, 0.05, 0.55) * (1.0 - s(t, 1.25, 1.65)));
    let yawn = hold(t, 0.45, 0.75, 1.0, 1.25);
    p.mouth = yawn;
    p.open = 1.0 - s(t, 0.35, 0.55) * (1.0 - s(t, 1.2, 1.35));
    p.ear_sway = 14.0 * yawn;
    p
}
const STRETCH: f32 = 1.75;

impl DogLive {
    pub fn new(seed: u32, at: Vec2) -> Self {
        DogLive {
            dog: Dog::new(),
            m: Sit,
            t: 0.0,
            clock: 0.0,
            pos: at,
            th: 38.0,
            om: 0.0,
            v: 0.0,
            pace: 0.0,
            ph: 0.0,
            look: Gaze::new(Vec2::ZERO),
            rng: Rng(seed | 1),
            last: sit(),
            off: sit().plus(&sit(), -1.0),
            off_t: 9.0,
            off_d: 0.1,
            ear: Bob::default(),
            perk: [Bob::default(); 2],
            perk_to: [0.0; 2],
            tail: Bob::default(),
            lean: Bob::default(),
            squash: Bob::default(),
            gear: Bob::default(),
            glad: 0.0,
            wag: 0.0,
            breath: 0.0,
            puffed: 0.0,
            turn: (0.0, 0.0, 1.0),
            stay: 1.0,
            seat: 0.0,
            wait: 5.0,
            fidget: (0, 9.0, 1.6),
            glance: None,
            taps: 0,
            tap_at: -9.0,
            paw: 1.0,
            called: false,
            held: false,
            wild: vec![],
            dir: 0.0,
            far_x: 0.0,
            back: false,
            puff: Vec2::ZERO,
            idle: 0.0,
            spot: 0.0,
            leap: (at, at),
            air: 0.4,
            perched: false,
            mood: Mood::Free,
        }
    }
    pub(crate) fn to(&mut self, m: M, d: f32) {
        self.m = m;
        self.t = 0.0;
        // The new pose starts from the old one and lets go of it over d seconds.
        let (p, _) = self.base();
        self.off = self.last.plus(&p, -1.0);
        self.off_t = 0.0;
        self.off_d = d;
        if m == Sit {
            self.seat = 0.0;
            self.wait = self.rng.within(4.0, 6.4);
            self.fidget = (0, 9.0, self.rng.within(0.9, 1.9));
        }
    }
    fn vmax(&self, i: &Input) -> f32 {
        (5.0 * (i.field.x / 3.7).max(1.0)).min(8.5)
    }
    /// The seat it takes for a viewer: three quarters, on the side it already faces.
    fn front(&self) -> f32 {
        if self.th.abs() < 14.0 {
            self.th.signum() * 20.0
        } else {
            self.th.signum() * 38.0
        }
    }
    fn begin_turn(&mut self, to: f32, d: f32) {
        self.turn = (self.th, self.th + wrap(to - self.th), d);
    }
    fn on_me(&self, p: Vec2) -> bool {
        (p.x - self.pos.x).abs() < 0.32 && p.y - self.pos.y > -0.80 && p.y - self.pos.y < 0.06
    }
    /// Where the face would point to look at a spot on the field.
    fn aim(&self, p: Vec2) -> Vec2 {
        let d = p - (self.pos - Vec2::new(0.0, 0.48));
        Vec2::new((d.x / 0.80 * 50.0).clamp(-74.0, 74.0), (d.y / 0.8 * 24.0).clamp(-26.0, 26.0))
    }

    fn base(&self) -> (Pose, f32) {
        let t = self.t;
        match self.m {
            Sit => (sit(), 0.0),
            Crouch => (crouch(), 0.0),
            Stalk => (stalk(self.ph), 0.0),
            Go => {
                let p = gait(self.ph, self.pace);
                let fast = self.pace * (self.v / 4.0).clamp(0.0, 1.0);
                (p, fast * 0.085 * ((self.ph - 0.14) * TAU).sin().max(0.0))
            }
            Brake => (brake((t / 0.5).min(1.0)), 0.0),
            Stand => (stand(), 0.0),
            Step => (stand().mix(&gait(self.ph, 0.0), hold(t / self.turn.2, 0.0, 0.12, 0.88, 1.0)), 0.0),
            Shuffle => (sit().mix(&gait(self.ph, 0.0), 0.62 * hold(t / self.turn.2, 0.0, 0.2, 0.75, 1.0)), 0.0),
            Drowse => (drowse(t), 0.0),
            Sleep => {
                let mut p = lie();
                // In slowly, out faster.
                let k = (t / 3.1).rem_euclid(1.0);
                let b = if k < 0.52 { smooth(k / 0.52) } else { 1.0 - smooth((k - 0.52) / 0.40) };
                p.breath = 15.0 * b;
                p.pel.y += 0.052 * b;
                p.pel.z -= 0.07 * b;
                p.tail.y -= 34.0 * b;
                p.tail.x += 9.0 * b;
                p.pel_rot.x += 1.5 * b;
                p.head.x -= 3.0 * b;
                p.neck.x -= 1.5 * b;
                p.sq = -0.012 * b;
                p.head.z += 2.5 * b;
                p.len = 1.0 + 0.05 * b;
                p.ear_sway = 9.0 * b;
                p.wag = 6.0 * drift(t, 0.21, 0.0);
                // Now and then it runs in a dream.
                let d = (t - 4.0).rem_euclid(9.0);
                let paws = hold(d, 0.0, 0.15, 0.7, 0.9);
                p.fl.z += 0.05 * paws * (d * 6.0 * TAU).sin();
                p.fl.y += 0.05 * paws * (d * 6.0 * TAU).cos().max(0.0);
                p.ear_r += 0.35 * go(d, 0.1, 0.24, 0.05) * hold(d, 0.0, 0.05, 1.0, 1.2);
                p.wag += 14.0 * paws * (d * 3.0 * TAU).sin();
                (p, 0.0)
            }
            Wake => {
                // An ear and one look first, then the front half, then the rest.
                let mut p = lie().mix(&sit(), spring(t, 0.16, 0.24));
                p.neck.x -= 30.0 * hold(t, 0.04, 0.16, 0.2, 0.4);
                p.open = 0.36 * s(t, 0.0, 0.06) + 0.64 * s(t, 0.14, 0.26);
                (p, 0.0)
            }
            Stretch => (stretch(t), 0.0),
            Paw => (paw(t, self.paw).0, 0.0),
            Bark => (bark(t), 0.0),
            Leap => leap(t),
            Pounce => {
                let (p, h, _) = pounce(t);
                (p, h)
            }
            Shake => (shake(t), 0.0),
            Hop => {
                let a = cut(t, GATHER, GATHER + self.air);
                (hop(t, self.air), (0.22 + 0.10 * (self.leap.1 - self.leap.0).length()) * 4.0 * a * (1.0 - a))
            }
            Pet => {
                let mut p = sit();
                let k = s(t, 0.0, 0.25);
                p.happy = if t > 0.22 { 1.0 } else { 0.0 };
                p.open = 1.0 - s(t, 0.08, 0.22);
                p.neck.x -= 8.0 * k;
                p.head.x -= 9.0 * k;
                p.head.z -= 13.0 * k * self.paw;
                p.neck.z -= 9.0 * k * self.paw;
                p.pel_rot.z -= 5.0 * k * self.paw;
                p.sq = 0.03 * k;
                // Found the spot: the hind leg goes by itself.
                let l = s(t, 1.1, 1.5);
                let w = (t * 6.2 * TAU).sin();
                p.hl = p.hl + v(0.06, 0.16 + 0.07 * w, 0.05) * l;
                p.phl += (20.0 + 14.0 * w) * l;
                p.pel_rot.z += 5.0 * l;
                p.head.z += 2.0 * l * w;
                (p, 0.0)
            }
        }
    }

    /// Small things a seated dog does while it waits: 1 an ear, 2 a glance, 3 its weight, 4 the tail, 5 the nose.
    fn fidgets(&mut self, dt: f32) {
        self.fidget.1 += dt;
        self.fidget.2 -= dt;
        if self.fidget.2 < 0.0 {
            let mut k = 1 + (self.rng.next() * 5.0) as u8;
            if k == self.fidget.0 {
                k = 1 + k % 5;
            }
            self.fidget = (k, 0.0, self.rng.within(1.7, 3.3));
            if k == 2 {
                let x = self.rng.within(34.0, 52.0) * if self.rng.next() < 0.5 { -1.0 } else { 1.0 };
                self.glance = Some((Vec2::new(x, self.rng.within(-8.0, 6.0)), self.rng.within(0.7, 1.2)));
            }
        }
    }
    fn fidget_pose(&self, p: &mut Pose) {
        let t = self.fidget.1;
        match self.fidget.0 {
            1 => {
                let e = if self.wait > 5.2 { &mut p.ear_l } else { &mut p.ear_r };
                *e += 0.55 * go(t, 0.0, 0.10, 0.05) + 0.35 * go(t, 0.22, 0.32, 0.05);
            }
            3 => {
                let k = hold(t, 0.0, 0.3, 1.2, 1.6);
                p.pel.x += 0.05 * k;
                p.pel_rot.z += 3.0 * k;
                p.neck.z -= 2.5 * k;
                let l = hold(t, 0.10, 0.22, 0.30, 0.42);
                p.fr.y += 0.13 * l;
                p.pfr -= 24.0 * l;
            }
            4 => p.wag += 30.0 * hold(t, 0.0, 0.2, 0.9, 1.3) * (t * 3.4 * TAU).sin(),
            5 => {
                // Tests the air.
                let k = hold(t, 0.0, 0.25, 0.9, 1.2);
                p.head.x -= 8.0 * k + 2.2 * k * (t * 6.0 * TAU).sin();
                p.sq -= 0.012 * k * (t * 6.0 * TAU).sin();
            }
            _ => {}
        }
    }

    fn shook(&mut self, i: &Input) -> bool {
        // Five quick reversals within a second, wherever the pointer is.
        let dx = i.at.x - self.far_x;
        if dx * self.dir < 0.0 && dx.abs() > 0.09 {
            self.wild.push(self.clock);
            self.dir = dx.signum();
            self.far_x = i.at.x;
        } else if dx * self.dir >= 0.0 && dx != 0.0 {
            self.far_x = i.at.x;
            if self.dir == 0.0 {
                self.dir = dx.signum();
            }
        }
        let c = self.clock;
        self.wild.retain(|t| c - t < 1.0);
        if self.wild.len() >= 6 {
            self.wild.clear();
            return true;
        }
        false
    }
}

impl Brain for DogLive {
    fn state(&self) -> &'static str {
        match self.m {
            Sit => "sit",
            Crouch => "crouch",
            Stalk => "stalk",
            Go => "go",
            Brake => "brake",
            Stand => "stand",
            Step => "step",
            Shuffle => "shuffle",
            Drowse => "drowse",
            Sleep => "sleep",
            Wake => "wake",
            Stretch => "stretch",
            Paw => "paw",
            Bark => "bark",
            Leap => "leap",
            Pounce => "pounce",
            Shake => "shake",
            Pet => "pet",
            Hop => "hop",
        }
    }

    fn event(&mut self, e: Event, i: &Input) {
        match e {
            Event::Tap => {
                // Something shows on this very frame, whatever it was doing.
                self.perk[0].v += 14.0;
                self.perk[1].v += 14.0;
                self.squash.v -= 2.2;
                self.v = 0.0;
                self.called = false;
                self.taps = if self.clock - self.tap_at < 1.5 { self.taps % 3 + 1 } else { 1 };
                self.tap_at = self.clock;
                self.paw = -(i.at.x - self.pos.x).signum() * if self.th.cos() < 0.0 { -1.0 } else { 1.0 };
                self.glad = 1.6;
                if matches!(self.m, Sleep) || self.m == Drowse && self.t > 3.4 {
                    self.to(Wake, 0.08);
                    return;
                }
                if i.calm {
                    self.look.blink = 0.16;
                    self.perk_to = [0.9, 0.9];
                    return;
                }
                if self.th.abs() > 60.0 {
                    self.th = self.front();
                }
                match self.taps {
                    1 => self.to(Paw, 0.06),
                    2 => self.to(Bark, 0.06),
                    _ => self.to(Leap, 0.06),
                }
            }
            Event::Call => {
                self.called = true;
                self.perk_to = [0.7, 0.7];
            }
            Event::Hold(on) => {
                self.held = on;
                if on && !matches!(self.m, Go) {
                    self.v = 0.0;
                    self.paw = (i.at.x - self.pos.x).signum();
                    self.to(Pet, 0.16);
                } else if self.m == Pet {
                    self.glad = 2.0;
                    self.to(Sit, 0.22);
                }
            }
            Event::Put(p) => {
                self.pos = p;
                self.perched = p.y < 0.7;
                self.v = 0.0;
                self.to(Sit, 0.01);
            }
            Event::Jump(p) => {
                self.perched = p.y < 0.7;
                let d = p - self.pos;
                self.leap = (self.pos, p);
                self.air = (0.30 + 0.07 * d.length()).clamp(0.34, 0.52);
                self.v = 0.0;
                self.turn = (self.th, d.x.signum() * (28.0 + 40.0 * (d.x.abs() / 1.2).min(1.0)), GATHER);
                self.perk_to = [0.8, 0.8];
                self.to(Hop, 0.10);
            }
            Event::Invite => {
                self.glad = 2.5;
                self.to(Leap, 0.10);
            }
            Event::Scroll(d) => {
                // The page moves under it: ears and rump lag, the feet hold on.
                let d = d.clamp(-3.0, 3.0);
                self.ear.v += 120.0 * d;
                self.squash.v += 0.75 * d.abs().min(1.5) * -d.signum();
                self.gear.v += 40.0 * d;
                self.perk_to = [0.5, 0.5];
            }
        }
    }

    fn step(&mut self, dt: f32, i: &Input) -> Out {
        self.t += dt;
        self.clock += dt;
        self.puff = Vec2::ZERO;
        self.off_t += dt;
        let vm = self.vmax(i);
        let seen = i.on && i.age < 2.6;
        let me = i.on && self.on_me(i.eye);
        // It stops beside a pointer that rests, and runs right up to one that moves.
        let to = i.at - self.pos;
        let d = if i.on { to.length() } else { 0.0 };
        let still = i.age > 0.09;
        let ring = if still { 0.40 } else { 0.10 };
        let moving = matches!(self.m, Go | Stalk);
        let free = self.mood == Mood::Free && !i.calm;
        let far = i.on
            && free
            && !me
            && d > ring
                + if moving {
                    0.0
                } else if matches!(self.m, Brake | Stand) {
                    0.12
                } else {
                    0.24 + i.leash
                };
        let fresh = far && (i.age < 0.6 || self.called);
        if i.mood != self.mood {
            self.mood = i.mood;
            if self.mood != Mood::Free && !matches!(self.m, Sit | Shuffle | Hop) {
                self.v = 0.0;
                self.to(Sit, 0.25);
            }
        }
        if i.on && i.age < 0.05 && self.shook(i) && free && self.m != Shake {
            self.v = 0.0;
            self.to(Shake, 0.10);
        }
        if matches!(self.m, Sit | Shuffle | Sleep | Drowse) {
            self.idle += dt;
        } else if moving {
            self.idle = 0.0;
        }

        // Eyes at once, the head a tenth of a second later, and only then the feet.
        self.spot = if fresh { self.spot + dt } else { 0.0 };
        match self.m {
            Sit | Shuffle => {
                self.seat += dt;
                if self.m == Shuffle {
                    let k = (self.t / self.turn.2).min(1.0);
                    self.th = self.turn.0 + (self.turn.1 - self.turn.0) * smooth(k);
                    if k >= 1.0 {
                        let seat = self.seat;
                        self.to(Sit, 0.12);
                        self.seat = seat;
                    }
                }
                if seen || self.mood != Mood::Free {
                    self.seat = self.seat.min(0.6);
                } else {
                    self.fidgets(dt);
                }
                // What it has watched for half a second, it turns to.
                let b = self.look.ago(0.55).x;
                if self.m == Sit && seen && !i.calm && (b - self.th).abs() > 58.0 && self.t > 0.3 {
                    self.begin_turn(b.clamp(-52.0, 52.0), 0.55);
                    self.to(Shuffle, 0.08);
                } else if fresh && self.spot > 0.11 {
                    self.to(Crouch, 0.10);
                } else if self.m == Sit && self.seat > self.wait && self.mood == Mood::Free {
                    self.to(Drowse, 0.10);
                }
            }
            Crouch => {
                // Turns its feet to where the head already looks.
                let a = to.x.atan2(to.y).to_degrees();
                let da = wrap(a - self.th);
                self.th = wrap(self.th + da.clamp(-1.0, 1.0) * da.abs().min(560.0 * dt));
                if !far {
                    self.to(Stand, 0.14);
                } else if self.t > 0.13 {
                    if d > 1.5 && still && i.age > 0.12 && self.idle > 3.0 && !self.called {
                        self.stay = self.rng.within(0.35, 0.60);
                        self.to(Stalk, 0.12);
                    } else {
                        self.launch(vm);
                    }
                }
            }
            Stalk => {
                self.v += (0.42 - self.v) * (8.0 * dt).min(1.0);
                self.steer(to, dt, 260.0);
                if !far {
                    self.to(Stand, 0.16);
                } else if self.t > self.stay || !still {
                    self.launch(vm);
                }
            }
            Go => {
                let run = self.v / vm;
                // Bends round the target at the end, to come up beside it.
                let a = to.x.atan2(to.y).to_degrees();
                let near = if still { 1.0 - s(d, 0.5, 1.6) } else { 0.0 };
                let side = if wrap(a - 0.0) > 0.0 { 1.0 } else { -1.0 };
                let bend = Vec2::from_angle((-side * 34.0 * near).to_radians()).rotate(to);
                let da = self.steer(bend, dt, 620.0 + 420.0 * (1.0 - run));
                let gap = (d - ring).max(0.0);
                if self.called && still && d < 1.2 && self.v > 1.2 {
                    let u = to / d.max(1e-3);
                    self.leap = (self.pos, i.at - u * 0.24);
                    self.th = to.x.atan2(to.y).to_degrees();
                    self.called = false;
                    self.v = 0.0;
                    self.to(Pounce, 0.07);
                } else if !far {
                    if run < 0.2 || self.v < 0.8 {
                        self.arrive(i);
                    } else {
                        self.back = !still;
                        self.halt();
                    }
                } else if run > 0.4 && gap < self.v * 0.10 && still {
                    self.back = false;
                    self.halt();
                } else if run > 0.45 && da.abs() > 112.0 {
                    self.back = true;
                    self.halt();
                } else {
                    let want = (gap * 14.0).clamp(0.5, vm) * (da.to_radians().cos() * 1.15).clamp(0.15, 1.0);
                    self.v += (want - self.v).clamp(-vm * 6.0 * dt, vm * 5.0 * dt);
                }
            }
            Brake => {
                self.v *= (-9.0 * dt).exp();
                if far && self.t > if self.back { 0.12 } else { 0.26 } {
                    self.to(Go, 0.10);
                    self.v = vm * 0.2;
                } else if self.t > 0.36 {
                    self.v = 0.0;
                    self.arrive(i);
                }
            }
            Stand => {
                self.v = 0.0;
                if fresh {
                    self.to(Go, 0.10);
                    self.v = 0.4;
                } else if self.t > self.stay && (i.age > 0.3 || !i.on) {
                    let f = self.front();
                    let dur = if i.settle { self.rng.within(0.66, 0.88) } else { 0.2 };
                    self.begin_turn(f, dur);
                    self.to(Step, 0.08);
                }
            }
            Step => {
                let k = (self.t / self.turn.2).min(1.0);
                self.th = wrap(self.turn.0 + (self.turn.1 - self.turn.0) * smooth(k));
                if fresh {
                    self.to(Go, 0.10);
                    self.v = 0.4;
                } else if k >= 1.0 {
                    self.glad = 1.2;
                    self.to(Sit, 0.34);
                }
            }
            Drowse => {
                if fresh || seen {
                    if self.t > 3.0 {
                        self.to(Wake, 0.10)
                    } else {
                        self.to(Sit, 0.12)
                    }
                    self.look.blink = 0.16;
                    self.perk_to = [0.8, 0.8];
                } else if self.t > DROWSE {
                    self.to(Sleep, 0.5);
                }
            }
            Sleep => {
                if seen || self.mood != Mood::Free {
                    self.perk_to = [0.9, 0.3];
                    self.to(Wake, 0.05);
                }
            }
            Wake => {
                if self.t > 0.62 || far && self.t > 0.42 {
                    if !far && free && self.rng.next() < 0.7 {
                        self.to(Stretch, 0.18)
                    } else {
                        self.to(Sit, 0.12)
                    }
                }
            }
            Stretch => {
                if fresh && self.t > 0.1 {
                    self.to(Crouch, 0.12)
                } else if self.t > STRETCH {
                    self.to(Sit, 0.34)
                }
            }
            Paw | Bark | Leap | Shake | Pounce => {
                let len = match self.m {
                    Paw => 0.95,
                    Bark => 1.0,
                    Leap => BOW + 0.95,
                    Pounce => POUNCE,
                    _ => SHAKE,
                };
                if self.m == Shake && self.th.abs() > 62.0 {
                    self.th = wrap(self.th + wrap(self.front() - self.th) * (7.0 * dt).min(1.0));
                }
                if self.m == Pounce {
                    let k = pounce(self.t).2;
                    self.pos = self.leap.0.lerp(self.leap.1, k);
                    if self.t >= 0.36 && self.t - dt < 0.36 {
                        self.puff = Vec2::new(0.0, 0.7);
                    }
                }
                // A pointer that leaves takes it along, once the blow has landed.
                let free_at = match self.m {
                    Paw => 0.42,
                    Bark => 0.30,
                    Leap => BOW + 0.62,
                    Pounce => 0.50,
                    _ => 1.1,
                };
                if fresh && self.t > free_at {
                    self.to(Crouch, 0.12);
                } else if self.t > len {
                    self.glad = 1.2;
                    if matches!(self.m, Pounce | Shake) {
                        self.arrive(i)
                    } else {
                        self.to(Sit, 0.2)
                    }
                }
            }
            Hop => {
                let land = GATHER + self.air;
                self.pos = self.leap.0.lerp(self.leap.1, cut(self.t, GATHER, land));
                self.th = if self.t < land {
                    self.turn.0 + (self.turn.1 - self.turn.0) * s(self.t, 0.0, GATHER)
                } else {
                    self.turn.1 + (self.turn.1.signum() * 34.0 - self.turn.1) * s(self.t, land + 0.05, land + 0.30)
                };
                if self.t >= land && self.t - dt < land {
                    self.puff = Vec2::new(0.0, 0.8);
                    self.squash.v -= 1.6;
                    self.ear.v += 90.0;
                }
                if self.t > land + 0.34 {
                    self.glad = 1.0;
                    self.to(Sit, 0.15);
                }
            }
            Pet => {
                if !self.held {
                    self.to(Sit, 0.22);
                }
            }
        }

        // The ground it covers.
        let r = self.th.to_radians();
        let v0 = Vec2::new(r.sin(), r.cos()) * self.v;
        if matches!(self.m, Go | Brake | Stalk) {
            self.pos += v0 * dt;
            if self.m != Hop && !self.perched {
                self.pos = self.pos.clamp(Vec2::new(0.42, 0.72), (i.field - Vec2::new(0.42, 0.08)).max(Vec2::new(0.43, 0.73)));
            }
        }
        let pace = ((self.v / vm - 0.10) / 0.36).clamp(0.0, 1.0);
        self.pace += (pace - self.pace) * (10.0 * dt).min(1.0);
        let stride = 0.97 + (3.3 - 0.97) * self.pace;
        let hz = match self.m {
            Step | Shuffle | Crouch => 1.5,
            _ => (self.v * 4.6 / stride).clamp(0.9, 3.0),
        };
        self.ph = (self.ph + hz * dt).rem_euclid(1.0);
        self.puffed = if self.v > 2.0 { (self.puffed + dt * 0.9).min(1.0) } else { (self.puffed - dt * 0.28).max(0.0) };
        self.breath += dt * (0.36 + 2.3 * self.puffed);

        // What it attends to.
        if let Some((_, t)) = &mut self.glance {
            *t -= dt;
            if *t < 0.0 {
                self.glance = None;
            }
        }
        let you = Vec2::new(0.0, -2.0);
        let want = match self.m {
            Go | Stalk | Crouch | Brake if i.on => {
                let a = to.x.atan2(to.y).to_degrees();
                Vec2::new(self.th + wrap(a - self.th).clamp(-62.0, 62.0), 0.0)
            }
            Stand if i.on && self.t < self.stay * 0.45 => self.aim(i.eye),
            Stand | Step => you,
            Drowse | Sleep => you,
            Hop if self.t < GATHER + self.air => Vec2::new(self.th * 0.8, if self.leap.1.y > self.leap.0.y { 16.0 } else { -4.0 }),
            Pounce if self.t < 0.62 => Vec2::new(self.th * 0.66, 8.0),
            Pounce => you,
            _ if self.mood == Mood::Busy => Vec2::new(-self.th.signum() * (50.0 - 16.0 * (self.clock * 0.8).rem_euclid(1.0)), 9.0),
            _ if self.mood != Mood::Free => you,
            _ if seen => {
                self.glance = None;
                self.aim(i.eye)
            }
            _ => self.glance.map_or(you, |g| g.0),
        };
        self.look.lag = if matches!(self.m, Go | Stalk | Brake) { 0.03 } else { 0.10 };
        let stiff = if matches!(self.m, Go | Stalk | Brake | Crouch) { 24.0 } else { 14.0 };
        self.look.step(want, stiff, dt, &mut self.rng);

        // Pose: the mode's own, plus what is left of the last one.
        let (mut p, hop) = self.base();
        if self.off_t < self.off_d {
            p = p.plus(&self.off, 1.0 - smooth(self.off_t / self.off_d));
            p.happy = p.happy.round();
        }
        self.last = p.clone();
        self.alive(&mut p, dt, i, v0);
        let f = self.dog.solve(&p);
        Out { frame: f, yaw: self.th, pos: self.pos, hop, puff: self.puff }
    }
}

impl DogLive {
    fn launch(&mut self, vm: f32) {
        self.v = vm * 0.22;
        self.squash.v += 1.6;
        self.puff = Vec2::new(self.th.to_radians().sin(), 0.5);
        self.to(Go, 0.10);
    }
    fn halt(&mut self) {
        self.puff = Vec2::new(-self.th.to_radians().sin(), 1.0);
        self.to(Brake, 0.08);
    }
    fn arrive(&mut self, i: &Input) {
        self.stay = if i.settle { self.rng.within(0.90, 1.28) } else { 0.08 };
        self.called = false;
        self.v = 0.0;
        self.to(Stand, 0.16);
    }
    fn steer(&mut self, to: Vec2, dt: f32, most: f32) -> f32 {
        let da = wrap(to.x.atan2(to.y).to_degrees() - self.th);
        let want = (da * 13.0).clamp(-most, most);
        self.om += (want - self.om) * (18.0 * dt).min(1.0);
        self.th = wrap(self.th + self.om * dt);
        da
    }

    /// Everything that never stops: breath, tail, ears, lids, and the parts that trail behind.
    fn alive(&mut self, p: &mut Pose, dt: f32, i: &Input, vel: Vec2) {
        let c = self.clock;
        let rest = match self.m {
            Sit | Stand | Pet => 1.0,
            Drowse => 1.0 - 0.6 * s(self.t, 0.0, 4.0),
            Step | Shuffle | Paw | Bark | Wake | Stretch => 0.5,
            _ => 0.0,
        };
        let b = (self.breath * TAU).sin();
        let heave = 1.0 + 1.6 * self.puffed;
        p.breath += 1.6 * rest * b * heave;
        p.pel.y += 0.017 * rest * b * heave;
        p.head.x += 1.2 * rest * (self.breath * TAU - 0.8).sin() * heave;
        p.head.z += 2.6 * rest * drift(c, 0.19, 0.2);
        p.ear_sway += 4.0 * rest * drift(c, 0.43, 0.3);
        if self.m != Sleep {
            p.mouth = p.mouth.max((0.42 + 0.16 * b) * s(self.puffed, 0.25, 0.6) * rest);
        }
        self.glad = (self.glad - dt).max(0.0);
        let hover = i.on && self.on_me(i.eye) && i.age < 2.6;
        let glad = if hover || self.m == Pet { 1.0 } else { self.glad.min(1.0) };
        self.wag += dt * (0.62 + 2.9 * glad);
        p.wag += rest * (20.0 + 14.0 * glad) * (self.wag * TAU).sin();
        p.pel_rot.z += rest * 2.2 * glad * (self.wag * TAU + 0.5).sin();
        if self.m == Sit {
            self.fidget_pose(p);
        }
        // Moods sit on the body: both ears up and a lit mic; a mark round the headset; one ear, a tilt and a paw.
        let u = c.rem_euclid(2.6);
        match self.mood {
            Mood::Listen => {
                self.perk_to = [1.0, 1.0];
                p.neck.x += 7.0;
                p.head.z -= 7.0 + 3.0 * (c * 0.5 * TAU).sin();
                p.mic = 0.55 + 0.45 * (c * 1.1 * TAU).sin();
            }
            Mood::Busy => {
                p.busy = (c * 0.95).rem_euclid(1.0).max(0.001);
                self.perk_to = [0.12, 0.12];
            }
            Mood::Ask => {
                self.perk_to = [1.0, 0.1];
                let k = go(u, 0.1, 1.7, 0.12);
                p.head.z += 19.0 * k;
                p.neck.z += 4.0 * k;
                let l = hold(u, 0.25, 0.40, 1.5, 1.7);
                let w = cut(u, 0.62, 0.66) - s(u, 0.8, 1.0) + cut(u, 1.06, 1.10) - s(u, 1.24, 1.44);
                p.fr = p.fr.lerp(v(-0.66, 0.98 + 0.26 * w, 0.60 + 0.10 * w), l);
                p.pfr -= 62.0 * l;
            }
            Mood::Talk => {
                let m = chat(c);
                p.mouth = p.mouth.max(m);
                self.perk_to = [0.22, 0.22];
                p.head.x -= 5.0 * m - 3.0 * drift(c, 0.55, 0.1);
                p.head.z += 6.0 * drift(c, 0.42, 0.6);
                p.ear_sway += 6.0 * m;
                p.sq -= 0.02 * m;
                p.wag += 9.0 * (c * 1.5 * TAU).sin();
            }
            Mood::Free => {}
        }
        // The head goes its own way, a little of it in the neck.
        let l = &self.look;
        let quiet = if self.m == Sleep {
            0.0
        } else if self.m == Drowse {
            1.0 - s(self.t, 0.4, 1.4)
        } else {
            1.0
        };
        let share = if matches!(self.m, Go | Stalk | Brake) { 0.72 } else { 1.0 };
        let r = (wrap(l.head.x * share - self.th)).clamp(-80.0, 80.0);
        // Asleep it keeps its nose where the drawing likes it.
        let r = r * quiet + cheat(self.th, 0.6) * (1.0 - quiet);
        p.head.y += r;
        p.neck.y += 0.30 * r;
        p.head.x += l.head.y * 0.75 * quiet;
        p.neck.x += l.head.y * 0.25 * quiet;
        p.head.z -= l.head.x * 0.10 * quiet;
        let g = (l.eye - l.head) / 26.0;
        p.gaze += Vec2::new(g.x + l.head.x / 72.0 * 0.45, -g.y - l.head.y / 60.0).clamp(Vec2::splat(-1.25), Vec2::splat(1.25)) * quiet;
        if !matches!(self.m, Sleep | Pet) {
            p.open = p.open.min(l.lids());
        }
        // Ears trail the head and the run, and stand up when something happens.
        let turn = l.head.x;
        let ax = (vel.x - self.lean.x) * 0.0;
        let _ = (turn, ax);
        for k in 0..2 {
            let hz = if self.m == Sleep { 0.0 } else { self.perk_to[k] };
            p.ear_l += if k == 0 { self.perk[0].to(hz, 420.0, 22.0, dt) } else { 0.0 };
            p.ear_r += if k == 1 { self.perk[1].to(hz, 420.0, 22.0, dt) } else { 0.0 };
            // Interest fades unless something keeps it up.
            let keep = if hover {
                0.35
            } else if matches!(self.m, Sit | Stand) && i.on && i.age < 1.2 {
                0.30
            } else {
                0.0
            };
            self.perk_to[k] += (keep - self.perk_to[k]) * (2.6 * dt).min(1.0);
        }
        if i.on && i.age < 0.03 && !matches!(self.m, Go | Sleep | Brake) {
            self.perk_to = [self.perk_to[0].max(0.75), self.perk_to[1].max(0.75)];
        }
        p.ear_sway += self.ear.to(0.0, 160.0, 11.0, dt);
        // Leans into its turns; the trunk bends the same way.
        let bank = if self.m == Go { (self.om * self.v / 900.0).clamp(-1.0, 1.0) } else { 0.0 };
        let k = self.lean.to(bank, 150.0, 17.0, dt);
        p.pel_rot.z -= 13.0 * k;
        p.spine.y += 16.0 * k;
        p.tail.y -= 34.0 * k;
        p.wag += self.tail.to(0.0, 90.0, 9.0, dt);
        let q = self.squash.to(0.0, 280.0, 15.0, dt).clamp(-0.22, 0.18);
        p.pel.y *= 1.0 + 0.55 * q;
        p.len *= 1.0 - 0.45 * q;
        p.sq -= 0.35 * q;
        p.gear += self.gear.to(0.0, 220.0, 12.0, dt);
    }
}
