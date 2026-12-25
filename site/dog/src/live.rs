//! What a living mascot needs: the pointer, a sense of time, and a head that
//! leads the body. Lengths are in sprite widths, x to the right, y down the field.
use crate::rig::{ramp, Frame};
use glam::Vec2;

#[derive(Clone, Copy, Default, PartialEq, Debug)]
pub enum Mood {
    #[default]
    Free,
    Listen,
    Busy,
    Ask,
    Talk,
}

#[derive(Clone, Copy, Debug)]
pub struct Input {
    /// Where the pointer is, or was last.
    pub at: Vec2,
    /// Where the eyes go for it: the same spot, unless the ground it may run on is only a strip.
    pub eye: Vec2,
    /// How much further than usual the pointer must be before it gets up.
    pub leash: f32,
    pub on: bool,
    /// Seconds since it last moved.
    pub age: f32,
    pub field: Vec2,
    pub calm: bool,
    pub mood: Mood,
    /// Take time to settle after a stop. Off: sit at once.
    pub settle: bool,
}
impl Default for Input {
    fn default() -> Self {
        Input { at: Vec2::ZERO, eye: Vec2::ZERO, leash: 0.0, on: false, age: 99.0, field: Vec2::new(6.0, 2.4), calm: false, mood: Mood::Free, settle: true }
    }
}

/// Things that happen at a moment.
#[derive(Clone, Copy, Debug)]
pub enum Event {
    /// On the mascot.
    Tap,
    /// On the ground.
    Call,
    Hold(bool),
    Scroll(f32),
    /// Jump to that spot, whatever is under it.
    Jump(Vec2),
    /// Be there, sitting, from one moment to the next. For when nobody sees it.
    Put(Vec2),
    /// Bow and hop: come and play.
    Invite,
}

pub struct Out {
    pub frame: Frame,
    pub yaw: f32,
    pub pos: Vec2,
    /// Height off the ground, in widths.
    pub hop: f32,
    /// Dust kicked up on this step: how much, and which way.
    pub puff: Vec2,
}

pub trait Brain {
    fn step(&mut self, dt: f32, i: &Input) -> Out;
    fn event(&mut self, e: Event, i: &Input);
    fn state(&self) -> &'static str;
}

/// How open a talking mouth is at time c: syllables of uneven size, in phrases with a breath between.
pub fn chat(c: f32) -> f32 {
    let u = c.rem_euclid(2.4);
    let n = (c * 5.4).floor();
    let r = ((n * 12.9898).sin() * 43758.547).rem_euclid(1.0);
    let k = (c * 5.4).rem_euclid(1.0);
    (0.35 + 0.65 * r) * (k * std::f32::consts::PI).sin().powf(0.7) * crate::rig::hold(u, 0.0, 0.08, 1.70, 1.80)
}

pub struct Rng(pub u32);
impl Rng {
    pub fn next(&mut self) -> f32 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 17;
        self.0 ^= self.0 << 5;
        (self.0 >> 8) as f32 / (1u32 << 24) as f32
    }
    pub fn within(&mut self, a: f32, b: f32) -> f32 {
        a + (b - a) * self.next()
    }
}

pub fn wrap(a: f32) -> f32 {
    (a + 180.0).rem_euclid(360.0) - 180.0
}

/// A weight on a spring.
#[derive(Clone, Copy, Default)]
pub struct Bob {
    pub x: f32,
    pub v: f32,
}
impl Bob {
    pub fn to(&mut self, target: f32, stiff: f32, damp: f32, dt: f32) -> f32 {
        self.v += ((target - self.x) * stiff - self.v * damp) * dt;
        self.x += self.v * dt;
        self.x
    }
}

/// Eyes, then head, then body. Angles are where the face points as the viewer sees it:
/// yaw to the right, pitch down.
pub struct Gaze {
    pub eye: Vec2,
    eye_to: Vec2,
    pub head: Vec2,
    vel: Vec2,
    head_to: Vec2,
    past: std::collections::VecDeque<Vec2>,
    clock: f32,
    /// Counts down through a blink.
    pub blink: f32,
    pub next_blink: f32,
    pub lag: f32,
}
const TICK: f32 = 1.0 / 120.0;
impl Gaze {
    pub fn new(a: Vec2) -> Self {
        Gaze {
            eye: a,
            eye_to: a,
            head: a,
            vel: Vec2::ZERO,
            head_to: a,
            past: std::iter::repeat(a).take(120).collect(),
            clock: 0.0,
            blink: 0.0,
            next_blink: 1.5,
            lag: 0.10,
        }
    }
    /// The target some time ago.
    pub fn ago(&self, s: f32) -> Vec2 {
        self.past[((s / TICK) as usize).min(self.past.len() - 1)]
    }
    pub fn step(&mut self, want: Vec2, stiff: f32, dt: f32, rng: &mut Rng) {
        self.clock += dt;
        while self.clock >= TICK {
            self.clock -= TICK;
            self.past.push_front(want);
            self.past.truncate(120);
        }
        // Eyes jump; they do not glide.
        if (want - self.eye_to).length() > 4.0 {
            self.eye_to = want;
        }
        self.eye += (self.eye_to - self.eye) * (45.0 * dt).min(1.0);
        let t = self.ago(self.lag);
        // A big turn of the head takes a blink with it.
        if (t - self.head_to).length() > 30.0 {
            self.head_to = t;
            if self.blink <= 0.0 {
                self.blink = 0.16;
            }
        } else if (t - self.head).length() > 2.0 {
            self.head_to = self.head_to.lerp(t, (6.0 * dt).min(1.0));
        }
        let a = (t - self.head) * stiff * stiff - self.vel * 1.55 * stiff;
        self.vel += a * dt;
        self.head += self.vel * dt;
        self.blink = (self.blink - dt).max(0.0);
        self.next_blink -= dt;
        if self.next_blink < 0.0 {
            self.blink = 0.16;
            self.next_blink = if rng.next() < 0.22 { 0.26 } else { rng.within(1.4, 4.2) };
        }
    }
    /// 1 open, 0 shut.
    pub fn lids(&self) -> f32 {
        if self.blink <= 0.0 {
            return 1.0;
        }
        let k = 1.0 - self.blink / 0.16;
        1.0 - ramp(k, 0.0, 0.35) * (1.0 - ramp(k, 0.55, 1.0))
    }
}

/// Two sines that never quite repeat.
pub fn drift(t: f32, hz: f32, o: f32) -> f32 {
    0.7 * ((t * hz + o) * std::f32::consts::TAU).sin() + 0.3 * ((t * hz * 1.618 + o * 2.7) * std::f32::consts::TAU).sin()
}
