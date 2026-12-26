// The dog on the front page: app.js, herd.js and dog.wasm as they ship, in a page made of the few things
// they ask for. Layout, clock and WebGL are fakes; test_herd.py runs this with the site's other tests.
import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { after, test } from "node:test";
import { pathToFileURL } from "node:url";

const read = name => readFileSync(new URL("../../site/static/" + name, import.meta.url));
const home = mkdtempSync(join(tmpdir(), "herd-"));
after(() => rmSync(home, { recursive: true, force: true }));
let pages = 0;

/** An object that takes any call or read, for WebGL and the 2D canvas. */
const anything = () => new Proxy(() => {}, { get: (_, k) => k === "getExtension" ? () => null : k === Symbol.toPrimitive ? () => 1 : anything(), apply: () => anything(), set: () => true });

/** The front page at one window size, with the script running. */
async function page({ width, height = 700, buttons = 360, margin = 16, touch = width <= 640 }) {
  const narrow = width <= 640, dom = { scroll: 0, ms: 1000, frames: [], sight: [], size: [], drawn: 0 };
  class El {
    constructor(name, box = [0, 0, 0, 0]) {
      Object.assign(this, { name, box, on: {}, attrs: {}, kids: {}, dataset: {}, hidden: false, textContent: "", offsetWidth: 100, offsetHeight: 30, style: { setProperty() {} } });
      const names = new Set();
      this.classList = { add: k => names.add(k), remove: k => names.delete(k), contains: k => names.has(k), toggle: (k, on) => on ? names.add(k) : names.delete(k) };
    }
    get clientWidth() { return this.box[2]; }
    get clientHeight() { return this.box[3]; }
    getBoundingClientRect() { const [l, t, w, h] = this.box, top = t - dom.scroll; return { left: l, top, width: w, height: h, right: l + w, bottom: top + h }; }
    addEventListener(k, f) { (this.on[k] ??= new Set()).add(f); }
    removeEventListener(k, f) { this.on[k]?.delete(f); }
    fire(k, e = {}) { for (const f of [...this.on[k] ?? []]) f({ target: this, preventDefault() {}, ...e }); }
    setAttribute(k, v) { this.attrs[k] = v; }
    getAttribute(k) { return this.attrs[k] ?? null; }
    querySelector(s) { return this.kids[s]?.[0] ?? null; }
    querySelectorAll(s) { return this.kids[s] ?? []; }
    closest() { return this.name === "button" ? this : null; }
    append(el) { el.in = this; }
    after(el) { hero.kids.video = [el]; }
    remove() { this.in = null; }
    getContext(kind) { if (kind === "2d") { const g = anything(); return new Proxy(g, { get: (t, k) => k === "clearRect" ? () => { dom.drawn++; } : g[k], set: () => true }); } return anything(); }
    click() { document.activeElement = this; this.fire("click"); }
  }
  class Video extends El {
    paused = true; ended = false; currentTime = 0;
    play() { this.paused = this.ended = false; this.fire("play"); return Promise.resolve(); }
    pause() { if (this.paused) return; this.paused = true; this.fire("pause"); }
    finish() { this.paused = this.ended = true; this.fire("pause"); this.fire("ended"); }
  }
  const W = width - 16, H = 740, box = (l, t, w, h) => [8 + l, 97 + t, w, h];
  const hero = new El("hero", box(0, 0, W, H)), pz = new El("button"), still = new El("img"), trip = new El("trip", box(margin, 26, W - 2 * margin, H - 52));
  const bubble = new El("bubble", narrow ? box(16, 430, W - 32, 90) : box(W * .45, 200, W * .2, 90));
  pz.hidden = true; Object.assign(pz.attrs, { "data-pause": "Pause", "data-play": "Play" }); pz.kids.use = [new El("use")];
  still.attrs["data-clip"] = "clip.mp4"; still.currentSrc = ""; bubble.attrs["data-at"] = "1.2";
  trip.kids["[data-at]"] = [bubble];
  // The first column: a paragraph and the two buttons. Both boxes are as wide as the column; what is in them is not.
  const column = narrow ? W - 32 : W * .45 - 44, words = new El("lead", box(16, buttons - 130, column, 116)), acts = new El("acts", box(16, buttons, column, 44));
  words.lines = box(16, buttons - 130, 350, 116);
  acts.children = [box(16, buttons, 124, 44), box(150, buttons, 176, 44)].map(at => new El("button", at));
  acts.parentElement = { children: [words, acts] };
  hero.kids = { ".h3g": [trip], ".acts": [acts], ".trip": [new El("talk", bubble.box)], ".dev": [new El("dev", narrow ? undefined : box(W * .7, 60, 262, 560))], "[data-at]": [bubble] };
  // herd.js imports as a module whatever the Node version, and anew for each page.
  const herd = join(home, "herd" + pages++ + ".mjs");
  writeFileSync(herd, read("herd.js"));
  Object.assign(hero.attrs, { "data-herd": pathToFileURL(herd).href });
  Object.assign(hero.dataset, { dog: "dog.wasm", mouse: "m", touch: "t" });

  const root = new El("window"), watcher = list => class { constructor(f) { this.f = f; } observe(el) { list.push([el, this.f]); } disconnect() { this.f = () => {}; } };
  const document = Object.assign(new El("document"), {
    title: "", baseURI: "http://site/", readyState: "complete", activeElement: null, createElement: k => k === "video" ? new Video(k) : new El(k),
    createRange: () => { const range = new El("range"); range.selectNodeContents = el => { range.box = el.lines; }; return range; },
    kids: { ".pz": [pz], "[data-trip]": [trip], "[data-clip]": [still], "[data-herd]": [hero] },
  });
  dom.media = {};
  const world = {
    navigator: {},
    document, location: { href: "http://site/" }, innerHeight: height, devicePixelRatio: 1,
    matchMedia: q => dom.media[q] ??= Object.assign(new El(q), { matches: q === "(min-width:641px)" ? !narrow : q === "(hover:hover)" && !touch }),
    IntersectionObserver: watcher(dom.sight), ResizeObserver: watcher(dom.size),
    getComputedStyle: () => ({ getPropertyValue: () => "#fff" }),
    requestAnimationFrame: f => dom.frames.push(f), cancelAnimationFrame: () => { dom.frames.length = 0; },
    addEventListener: (k, f) => root.addEventListener(k, f), removeEventListener: (k, f) => root.removeEventListener(k, f),
    fetch: async () => ({ ok: true, arrayBuffer: async () => read("dog.wasm") }),
  };
  for (const [k, value] of Object.entries(world)) Object.defineProperty(globalThis, k, { value, configurable: true, writable: true });
  Object.defineProperty(globalThis, "scrollY", { get: () => dom.scroll, configurable: true });
  Object.defineProperty(globalThis, "window", { value: globalThis, configurable: true });
  performance.now = () => dom.ms;
  let started; // what start() gives to app.js
  globalThis.fetchHerd = async url => {
    const { start } = await import(url);
    return { start: async (...a) => started = await start(...a) };
  };
  (0, eval)(String(read("app.js")).replace("import(new URL(", "(url => fetchHerd(url.href))(new URL("));
  return Object.create(dom, Object.getOwnPropertyDescriptors({
    hero, pz, document,
    get video() { return hero.querySelector("video"); },
    get herd() { return started; },
    async ready() {
      for (let i = 0; i < 1000 && (!started || pz.hidden); i++) await new Promise(r => setTimeout(r, 5));
      assert.ok(started, "the dog did not start");
      for (const [el, f] of dom.sight) if (el === hero) f([{ isIntersecting: true }]);
      return this;
    },
    /** Lets time pass; only frames that were asked for run. Returns how many did. */
    pass(seconds, until = () => false) {
      let ran = 0;
      for (let t = 0; t < seconds && !until(); t += 1 / 60) {
        dom.ms += 1000 / 60;
        for (const f of dom.frames.splice(0)) { f(dom.ms); ran++; }
      }
      return ran;
    },
    scrollTo(y) { dom.scroll = y; root.fire("scroll"); },
    /** The mouse goes somewhere in the first screen and stays about there. Gives back the dog's place on each frame, in pixels from the left. */
    lead(x, seconds) {
      const seen = [];
      this.pass(seconds, () => {
        const at = started.state();
        hero.fire("pointermove", { pointerType: "mouse", isPrimary: true, clientX: 8 + x + seen.length % 2, clientY: hero.getBoundingClientRect().top + at.floor - 20 });
        seen.push(at.left + at.x * at.z);
        return false;
      });
      return seen;
    },
    /** As in a browser: only a new width gives the first screen another box; the window tells of both. */
    resize(w, h = globalThis.innerHeight) {
      const other = hero.box[2] !== w;
      hero.box[2] = w; globalThis.innerHeight = h;
      root.fire("resize");
      if (other) for (const [el, f] of dom.size) if (el === hero) f();
    },
  }));
}
const label = p => p.pz.hidden ? "hidden" : p.pz.getAttribute("aria-label");
const opened = async size => { const p = await (await page(size)).ready(); p.pass(20, () => p.herd.state().done); assert.ok(p.herd.state().done, "the opening did not end"); return p; };
const asleep = async size => { const p = await opened(size); p.pass(90); assert.equal(p.herd.state().dog, "sleep"); assert.equal(p.pass(1), 0, "asleep, it still draws"); return p; };

test("without a phone clip the button is there and holds the dog", async () => {
  const p = await opened({ width: 390 });
  assert.equal(p.video, null);
  assert.equal(label(p), "Pause");
  p.pz.click();
  assert.equal(label(p), "Play");
  p.pass(.1);
  assert.equal(p.pass(2), 0, "held, it still moves");
  p.hero.fire("pointermove", { pointerType: "mouse", clientX: 60, clientY: 500, isPrimary: true });
  p.hero.fire("pointerdown", { pointerType: "mouse", clientX: 60, clientY: 500, isPrimary: true });
  p.scrollTo(60);
  assert.equal(p.pass(1), 0, "a pointer or a scroll set it off again");
  p.pz.click();
  assert.equal(label(p), "Pause");
  assert.ok(p.pass(1) > 30);
  assert.ok(!p.herd.state().played, "it was led while held");
});

test("the button outlasts the phone clip", async () => {
  const p = await opened({ width: 1400, height: 800 });
  p.video.finish();
  p.document.activeElement = null;
  p.pz.fire("blur");
  await new Promise(r => setTimeout(r, 5));
  assert.equal(label(p), "Pause");
  p.pz.click();
  assert.equal(label(p), "Play");
  p.pass(.1);
  assert.equal(p.pass(1), 0);
  p.pz.click();
  assert.ok(p.video.ended, "it started the clip over");
  assert.ok(p.pass(1) > 30);
});

test("one press holds the clip and the dog, the next lets both go on", async () => {
  const p = await opened({ width: 1400, height: 800 });
  p.pz.click();
  assert.ok(p.video.paused);
  p.pass(.1);
  assert.equal(p.pass(1), 0);
  p.pz.click();
  assert.ok(!p.video.paused);
  assert.ok(p.pass(1) > 30);
});

test("a clip that the browser paused goes on after the button's next two presses", async () => {
  const p = await opened({ width: 1400, height: 800 });
  p.video.pause();
  assert.equal(label(p), "Pause"); // the dog still moves
  p.pz.click();
  p.pz.click();
  assert.ok(!p.video.paused);
});

test("paused before the dog has loaded, nothing comes in", async () => {
  const p = await page({ width: 1400, height: 800 });
  p.pz.click();
  assert.ok(p.video.paused);
  await p.ready();
  assert.equal(label(p), "Play");
  assert.equal(p.pass(3), 0);
  p.pz.click();
  p.pass(20, () => p.herd.state().done);
  assert.ok(p.herd.state().done);
});

test("when the dog leaves by itself, the button goes with it", async () => {
  const p = await opened({ width: 390 }), calm = p.media["(prefers-reduced-motion:reduce)"];
  calm.matches = true;
  calm.fire("change");
  assert.equal(label(p), "hidden");
  assert.equal(p.pass(1), 0);
});

test("the button is never hidden under the keyboard focus", async () => {
  const p = await opened({ width: 390 }), calm = p.media["(prefers-reduced-motion:reduce)"];
  p.document.activeElement = p.pz;
  calm.matches = true;
  calm.fire("change");
  assert.notEqual(label(p), "hidden");
  p.document.activeElement = null;
  p.pz.fire("blur");
  await new Promise(r => setTimeout(r, 5));
  assert.equal(label(p), "hidden");
});

for (const [from, to] of [[390, 500], [1400, 390]]) test(`a held dog is still in sight after the window goes from ${from} to ${to} px`, async () => {
  const p = await opened({ width: from });
  p.pz.click();
  p.pass(.1);
  const before = p.drawn;
  p.resize(to);
  const { left, right, x, z } = p.herd.state();
  assert.ok(p.drawn > before);
  assert.ok(left + x * z < right, "the dog is out of sight");
  assert.equal(p.pass(1), 0);
});

test("held in the middle of the opening, the dog is in sight after the window shrinks, and the opening goes on", async () => {
  const p = await (await page({ width: 1400, height: 800 })).ready();
  p.pass(2.5);
  assert.ok(p.herd.state().began && !p.herd.state().done);
  p.pz.click();
  p.pass(.1);
  p.resize(390);
  const { left, right, x, z } = p.herd.state();
  assert.ok(left + x * z < right, "the dog is out of sight");
  p.pz.click();
  p.pass(20, () => p.herd.state().done);
  assert.ok(p.herd.state().done);
});

for (const width of [390, 1400]) test("asleep, they follow a scroll to the new ground, " + width + " px", async () => {
  const p = await asleep({ width }), floor = p.herd.state().floor;
  p.scrollTo(80);
  p.pass(3);
  const now = p.herd.state().floor;
  assert.ok(now > floor + 30, "the ground stayed at " + now);
  assert.equal(now, Math.min(740 - 8, 700 - (97 - 80) - 5));
  p.pass(90);
  assert.equal(p.pass(1), 0, "it does not go back to rest");
});

test("asleep behind the edge of a low window, it still opens when you scroll", async () => {
  const p = await (await page({ width: 390, height: 542 })).ready();
  p.pass(120);
  assert.ok(p.herd.state().lurks && !p.herd.state().began);
  p.scrollTo(300);
  p.pass(20, () => p.herd.state().done);
  assert.ok(p.herd.state().done);
});

// The window in which the dog stopped at the end of the column, though the buttons are only half as wide.
const DESK = { width: 1248, height: 748, buttons: 480 };

test("beside the talk, the dog runs below the buttons to the left end", async () => {
  const p = await opened(DESK), way = p.lead(20, 4), { floor, z, left, buttons } = p.herd.state();
  assert.ok(way.at(-1) < 90, "it stopped at " + way.at(-1));
  assert.ok(left < 16);
  for (const b of buttons) assert.ok(floor - z * .95 > b.b - z * .31, "more than its ears are behind a button");
});

test("where there is no room below the buttons, it stops beside the words, and a scroll makes room", async () => {
  const p = await opened({ ...DESK, height: 590 }), { floor, z, buttons } = p.herd.state();
  assert.ok(floor - z * .95 < buttons[0].b - z * .3);
  const way = p.lead(20, 4), stop = way.at(-1);
  assert.ok(Math.min(...way) - z * .42 > 366, "it stands on the words");
  assert.ok(stop < 500, "it stopped at " + stop);
  p.scrollTo(140);
  p.pass(.25);
  const at = p.herd.state();
  assert.ok(at.floor > floor + 100);
  assert.ok(Math.abs(at.left + at.x * at.z - stop) < 5, "it was moved aside by the scroll");
  p.pass(1);
  assert.ok(p.lead(20, 4).at(-1) < 90);
});

test("the dog and its flock stay where they are on the page when the window gets lower", async () => {
  const p = await opened(DESK), place = s => [s.x, ...s.flock].map(x => s.left + x * s.z);
  p.pass(9);
  const before = place(p.herd.state());
  for (const height of [590, 748, 590]) { // out of sight no frame runs in between
    p.resize(1232, height);
    place(p.herd.state()).forEach((x, i) => assert.ok(Math.abs(x - before[i]) < 8, "one moved by " + (x - before[i])));
  }
});

test("the dog reaches the left end at every window height that has room for it", async () => {
  for (const buttons of [480, 480.37]) {
    const p = await opened({ ...DESK, buttons });
    let free = 0;
    for (let height = 560; height < 800; height++) {
      p.resize(1232, height);
      const { floor, left, z, buttons: [b] } = p.herd.state(), room = (floor - b.b) / .65;
      assert.equal(floor, Math.min(732, height - 102), "it did not see the new height");
      if (room > 84.2) { free++; assert.ok(left < 16, height + " px: it stops at " + left); } else assert.ok(left > 366 && z >= 84);
    }
    assert.ok(free > 100);
  }
});

test("the flock is never moved in one jump when a scroll takes its place away", async () => {
  const p = await opened({ ...DESK, height: 590 }), place = () => { const s = p.herd.state(); return s.flock.map(x => s.left + x * s.z); };
  p.scrollTo(140);
  p.pass(1);
  p.lead(1210, 5);
  for (let x = 1100; x > 20; x -= 60) p.lead(x, .5);
  assert.ok(Math.min(...place()) < 300, "the flock was not driven left");
  p.scrollTo(0);
  let before = place();
  p.pass(2, () => { const now = place(); now.forEach((x, i) => assert.ok(Math.abs(x - before[i]) < 60, "one jumped by " + (x - before[i]))); before = now; return false; });
  assert.ok(Math.min(...before) > 366, "it stands on the words");
});

test("on a wide screen the opening plays beside the phone, and then the whole width is free", async () => {
  const p = await opened({ ...DESK, width: 1936, height: 900, margin: 280 }), place = () => { const s = p.herd.state(); return s.flock.map(x => s.left + x * s.z); };
  const { stage, z } = p.herd.state();
  assert.ok(stage < 1720);
  assert.ok(Math.max(...place()) <= stage - z * .6);
  assert.ok(p.lead(20, 5).at(-1) < 90);
  assert.ok(p.lead(1900, 6).at(-1) > 1830);
  p.lead(20, 6);
  for (let x = 1100; x < 1750; x += 50) p.lead(x, .4);
  assert.ok(Math.max(...place()) > stage, "an agent cannot leave the stage");
});

for (const size of [{ width: 390 }, { ...DESK, height: 660, touch: true }]) test("under a finger, a browser bar that comes or goes does not disturb the dog, " + size.width + " px", async () => {
  const p = await opened(size);
  p.pass(9);
  const before = p.herd.state(), drawn = p.drawn;
  p.resize(size.width - 16, globalThis.innerHeight + 56);
  assert.deepEqual(p.herd.state(), before);
  assert.equal(p.drawn, drawn);
});

test("a window that gets lower makes the dog hop out from under the buttons, not vanish there", async () => {
  const p = await opened(DESK), place = () => { const s = p.herd.state(); return s.left + s.x * s.z; };
  p.lead(20, 4);
  let before = place();
  p.resize(1232, 590);
  p.pass(2, () => { const now = place(); assert.ok(Math.abs(now - before) < 60, "it jumped by " + (now - before)); before = now; return false; });
  assert.ok(before > 366);
});

test("a window that shrinks in the opening still ends it beside the phone, with everyone in sight", async () => {
  for (const at of [1, 2, 3, 4, 4.3, 4.5, 4.6]) {
    const p = await (await page({ ...DESK, width: 3440, height: 900, margin: 1000 })).ready();
    p.pass(at);
    p.resize(1700);
    p.pass(20, () => p.herd.state().done);
    p.pass(4);
    const { left, right, stage, x, z, done, flock } = p.herd.state();
    assert.ok(done);
    for (const o of [x, ...flock]) assert.ok(left + o * z > left && left + o * z < right, at + " s: out of sight");
    assert.ok(Math.max(...flock) * z + left < stage + z * .2);
  }
});

test("paused, nobody is left behind the buttons when the window gets lower", async () => {
  const p = await opened(DESK), place = () => { const s = p.herd.state(); return s.flock.map(x => s.left + x * s.z); };
  p.lead(1210, 5);
  for (let x = 1100; x > 20; x -= 60) p.lead(x, .5);
  assert.ok(Math.min(...place()) < 300, "the flock was not driven left");
  p.pz.click();
  p.pass(.1);
  p.resize(1232, 590);
  assert.ok(Math.min(...place()) > 366);
});
