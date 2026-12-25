//! What the page calls. One dog; everything passes through flat buffers.
use crate::live::*;
use crate::rig::{Character, D};
use crate::{dog, dog_live, gl};
use glam::{Affine3A, Vec2};

struct World {
    who: dog::Dog,
    brain: dog_live::DogLive,
    plans: Vec<gl::Plan>,
    input: Input,
    buf: Vec<f32>,
    text: String,
}
static mut W: Option<World> = None;
fn w() -> &'static mut World {
    #[allow(static_mut_refs)]
    unsafe {
        W.as_mut().unwrap()
    }
}

#[no_mangle]
pub extern "C" fn boot(seed: u32, x: f32, y: f32) {
    let at = Vec2::new(x, y);
    let (who, brain) = (dog::Dog::new(), dog_live::DogLive::new(seed, at));
    let plans = who.skins().iter().map(|s| gl::plan(&who, s)).collect();
    unsafe { W = Some(World { who, brain, plans, input: Input::default(), buf: vec![], text: String::new() }) };
}
/// Shader sources, one per skin: its uniform count, a line break, the source, and a form feed between them.
#[no_mangle]
pub extern "C" fn shaders() -> *const u8 {
    let w = w();
    let st = w.who.style();
    let rgb = |c: crate::rig::Rgb| format!("{},{},{}", c[0], c[1], c[2]);
    let (rule, keep) = w.who.gl_lines();
    w.text = format!(
        "{} {} {} {} {} {} {}\u{c}{rule}\u{c}{keep}\u{c}",
        w.who.span(),
        st.sticker_w,
        st.line_w,
        st.line_min,
        st.stroke_w,
        rgb(st.sticker),
        rgb(dog::LINE)
    );
    w.text += &w.plans.iter().map(|p| format!("{}\n{}", gl::len(p), p.src)).collect::<Vec<_>>().join("\u{c}");
    w.text.as_ptr()
}
#[no_mangle]
pub extern "C" fn text_len() -> usize {
    w().text.len()
}
#[no_mangle]
pub extern "C" fn state() -> *const u8 {
    w().text = w().brain.state().into();
    w().text.as_ptr()
}
#[no_mangle]
pub extern "C" fn sense(on: u32, x: f32, y: f32, age: f32, fw: f32, fh: f32, calm: u32, mood: u32, settle: u32, ex: f32, ey: f32, leash: f32) {
    w().input = Input {
        at: Vec2::new(x, y),
        eye: Vec2::new(ex, ey),
        leash,
        on: on > 0,
        age,
        field: Vec2::new(fw, fh),
        calm: calm > 0,
        mood: [Mood::Free, Mood::Listen, Mood::Busy, Mood::Ask, Mood::Talk][mood.min(4) as usize],
        settle: settle > 0,
    };
}
#[no_mangle]
pub extern "C" fn event(k: u32, a: f32) {
    let w = w();
    let e = match k {
        0 => Event::Tap,
        1 => Event::Call,
        2 => Event::Hold(a > 0.0),
        4 => Event::Invite,
        _ => Event::Scroll(a),
    };
    let i = w.input;
    w.brain.event(e, &i);
}
#[no_mangle]
pub extern "C" fn jump(x: f32, y: f32) {
    let w = w();
    let i = w.input;
    w.brain.event(Event::Jump(Vec2::new(x, y)), &i);
}
#[no_mangle]
pub extern "C" fn put(x: f32, y: f32) {
    let w = w();
    let i = w.input;
    w.brain.event(Event::Put(Vec2::new(x, y)), &i);
}
/// x, y, hop, yaw, puff x, puff size; the face; then for every skin its rect, depth range and uniforms.
#[no_mangle]
pub extern "C" fn step(dt: f32) -> *const f32 {
    let w = w();
    let n = (dt / 0.017).ceil().max(1.0);
    let i = w.input;
    let mut puff = Vec2::ZERO;
    let mut o = w.brain.step(dt / n, &i);
    for _ in 1..n as usize {
        if o.puff != Vec2::ZERO {
            puff = o.puff;
        }
        o = w.brain.step(dt / n, &i);
    }
    if o.puff != Vec2::ZERO {
        puff = o.puff;
    }
    w.buf.clear();
    w.buf.extend([o.pos.x, o.pos.y, o.hop, o.yaw, puff.x, puff.y]);
    gl::face(&o.frame.face, &mut w.buf);
    let view = Affine3A::from_rotation_x(9.0 * D) * Affine3A::from_rotation_y(o.yaw * D);
    let b: Vec<Affine3A> = o.frame.bones.iter().map(|m| view * *m).collect();
    for (p, s) in w.plans.iter().zip(w.who.skins()) {
        gl::fill(p, s, &b, &mut w.buf);
    }
    w.buf.as_ptr()
}
#[no_mangle]
pub extern "C" fn len() -> usize {
    w().buf.len()
}
