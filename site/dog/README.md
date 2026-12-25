# The dog on the front page

The Rust source of `site/static/dog.wasm`: the dog's bones, its poses, what it does next, and the
shaders that draw it. `site/static/herd.js` runs it; the site build only copies the finished file.
Its one library is glam (MIT or Apache-2.0).

| File | What is in it |
| --- | --- |
| `dog.rs`, `dog_clips.rs` | bones, skins, colours; poses and gaits |
| `dog_live.rs`, `live.rs` | what it does and when; the pointer, springs, the gaze |
| `gl.rs`, `sdf.rs` | one small shader per skin |
| `rig.rs`, `web.rs` | bones and inverse kinematics; what `herd.js` may call |

After a change, build it and copy the file:

```sh
cd site/dog
cargo build --release --target wasm32-unknown-unknown
cp target/wasm32-unknown-unknown/release/sheepdog_dog.wasm ../static/dog.wasm
```
