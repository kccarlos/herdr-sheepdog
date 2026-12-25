/* The dog and its flock, in front of the first screen of the front page. app.js loads this file and
   dog.wasm (source: site/dog) when the page is done, and only where motion is welcome. If anything here
   fails, the first screen stays as it is in the HTML. The layout never moves for it.

   It opens by itself: the dog peeks over the lower edge, rounds up the agents, fetches the one it
   missed, and bows. Then the visitor leads it: with the mouse, or with a finger that drags sideways or
   taps. A finger that goes up or down scrolls the page as ever. Asleep, it draws nothing until called. */

const FLOOR = .82; // where the ground lies in the dog's own field, in widths of the dog
const WIDE = 1.18; // the dog's picture against the dog's width
const TALL = .95, TUCK = .3; // how tall it stands, and how much of that may pass behind a button
const now = () => performance.now();
const clamp = (x, a, b) => Math.max(a, Math.min(b, x));

/* ---------- drawing the dog ---------- */

/* Rust decides what the dog does and poses its bones. One small shader per skin marches the shape;
   two more passes add the contour lines and the sticker's edge. */
async function openDog(url, seed) {
  const answer = await fetch(url);
  if (!answer.ok) throw Error(url + " answers " + answer.status);
  const rust = (await WebAssembly.instantiate(await answer.arrayBuffer(), {})).instance.exports;
  const text = p => new TextDecoder().decode(new Uint8Array(rust.memory.buffer, p, rust.text_len()));
  rust.boot(seed, -9, FLOOR);
  const [numbers, edgeRule, keepRule, ...skins] = text(rust.shaders()).split("\f");
  const [SPAN, STICKER, LINE, STEP, STROKE, CREAM, DARK] = numbers.trim().split(" ");
  const span = SPAN * WIDE, canvas = document.createElement("canvas");
  const gl = canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: true, antialias: false, powerPreference: "low-power" });
  if (!gl) throw Error("no WebGL 2");

  const program = (vertex, fragment) => {
    const p = gl.createProgram();
    p.shaders = [[gl.VERTEX_SHADER, vertex], [gl.FRAGMENT_SHADER, fragment]].map(([kind, source]) => {
      const s = gl.createShader(kind);
      gl.shaderSource(s, source); gl.compileShader(s); gl.attachShader(p, s);
      return s;
    });
    gl.linkProgram(p);
    return p;
  };
  const num = x => (+x).toFixed(4), rgb = s => "vec3(" + s.split(",").map(v => num(v / 255)) + ")";
  // The quad of one skin: the dog's units in, clip space out, the ground at 92 % of the height.
  const QUAD = `#version 300 es
uniform vec4 Q;uniform float span,grow;out vec2 P;
void main(){vec2 c=vec2(gl_VertexID&1,gl_VertexID>>1);P=mix(Q.xy-grow,Q.zw+grow,c);gl_Position=vec4(P.x/span*2.,(P.y/span+.08)*2.-1.,0,1);}`;
  const FULL = `#version 300 es
void main(){vec2 c=vec2(gl_VertexID&1,gl_VertexID>>1);gl_Position=vec4(c*2.-1.,0,1);}`;
  const HEAD = `#version 300 es
precision highp float;precision highp int;uniform sampler2D A,B;uniform float u;
const float LW=${num(LINE)},LM=${num(STEP)};const vec3 LC=${rgb(DARK)},ST=${rgb(CREAM)};
float z(vec4 c){return ((c.x*255.+c.y)/255.-.5)*10.;}
bool eq(vec3 a,vec3 b){vec3 d=abs(a-b);return max(d.x,max(d.y,d.z))<.012;}
`;
  // Where one part passes in front of another, the far side is marked with the near side's depth.
  const EDGES = HEAD + `layout(location=0) out vec4 C;layout(location=1) out vec4 Z;
void main(){ivec2 p=ivec2(gl_FragCoord.xy);vec4 a=texelFetch(A,p,0);if(a.a<.002)discard;
float za=z(texelFetch(B,p,0)),best=0.;vec4 zb=vec4(0);vec3 col;int ia=int(a.a*255.+.5);
for(int i=0;i<4;i++){ivec2 q=p+ivec2(i==0?1:i==1?-1:0,i==2?1:i==3?-1:0);vec4 b=texelFetch(A,q,0);if(b.a<.002)continue;
vec4 t=texelFetch(B,q,0);float dz=z(t)-za;if(dz<LM||dz<=best)continue;
int ib=int(b.a*255.+.5);vec3 n=b.rgb,f=a.rgb;bool ok=true;vec3 c=LC;${edgeRule}if(ok){best=dz;zb=t;col=c;}}
if(best==0.)discard;C=vec4(col,.25+.75*clamp((best-LM)/.16,0.,1.));Z=zb;}`;
  const FINISH = HEAD + `uniform sampler2D E,F;out vec4 O;const float SW=${num(STICKER)},SK=${num(STROKE)};
bool keep(vec3 c){${keepRule}}
void main(){ivec2 p=ivec2(gl_FragCoord.xy);vec4 a=texelFetch(A,p,0);
if(a.a>.002){vec3 c=a.rgb;float za=z(texelFetch(B,p,0));bool k=keep(c);int r=int(ceil(LW*u));
 if(!k)for(int y=-r;y<=r;y++)for(int x=-r;x<=r;x++){float d=float(x*x+y*y);vec4 e=texelFetch(E,p+ivec2(x,y),0);
  if(e.a>0.&&d<=e.a*e.a*LW*LW*u*u&&z(texelFetch(F,p+ivec2(x,y),0))>za+.05){c=e.rgb;x=99;y=99;}}
 if(!k){float R=SK*u;for(int i=0;i<16;i++){float t=float(i)*.3927;vec2 o=vec2(cos(t),sin(t));
  if(texelFetch(A,p+ivec2(round(o*R)),0).a<.002||texelFetch(A,p+ivec2(round(o*R*.5)),0).a<.002){c=LC;break;}}}
 O=vec4(c,1);return;}
float R=SW*u,m=0.;for(int k=0;k<3;k++){float rr=R*(1.-float(k)*.33);for(int i=0;i<24;i++){float t=(float(i)+float(k)*.33)*.2618;
 if(texelFetch(A,p+ivec2(round(vec2(cos(t),sin(t))*rr)),0).a>.002){m=1.;break;}}if(m>0.)break;}
O=vec4(ST*m,m);}`;
  const parts = skins.map(s => { const cut = s.indexOf("\n"); return { size: +s.slice(0, cut), program: program(QUAD, s.slice(cut + 1)) }; });
  const edges = program(FULL, EDGES), finish = program(FULL, FINISH), all = [...parts.map(s => s.program), edges, finish];
  // The driver compiles them side by side where it can, without holding up the page.
  const ext = gl.getExtension("KHR_parallel_shader_compile");
  if (ext) while (!all.every(p => gl.getProgramParameter(p, ext.COMPLETION_STATUS_KHR))) await new Promise(r => setTimeout(r, 16));
  for (const p of all) if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw Error(gl.getShaderInfoLog(p.shaders[1]) || gl.getProgramInfoLog(p));
  for (const s of parts) for (const k of ["U", "F0", "F1", "F2", "R", "Q", "T", "G", "span", "grow"]) s[k] = gl.getUniformLocation(s.program, k);
  for (const p of [edges, finish]) {
    gl.useProgram(p);
    ["A", "B", "E", "F"].forEach((k, i) => gl.uniform1i(gl.getUniformLocation(p, k), i));
    p.u = gl.getUniformLocation(p, "u");
  }
  gl.bindVertexArray(gl.createVertexArray());

  const TILE = 8;
  let side = 0, textures = [], frames = [], depth = null, pose = null, lost = false;
  const bind = (unit, t) => { gl.activeTexture(gl.TEXTURE0 + unit); gl.bindTexture(gl.TEXTURE_2D, t); };
  const resize = n => {
    if (n === side) return;
    side = canvas.width = canvas.height = n;
    textures.forEach(t => gl.deleteTexture(t)); frames.forEach(f => gl.deleteFramebuffer(f)); gl.deleteRenderbuffer(depth);
    const c = n / TILE;
    textures = [[n, n], [n, n], [n, n], [n, n], [c * 4, c * 3], [c * 4, c * 3]].map(([w, h]) => {
      const t = gl.createTexture();
      bind(0, t); gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, w, h);
      for (const k of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, k, gl.NEAREST);
      return t;
    });
    // The skins with their depth, the contours, and the coarse look, each a pair of textures.
    frames = [0, 2, 4].map(i => {
      const f = gl.createFramebuffer();
      gl.bindFramebuffer(gl.FRAMEBUFFER, f);
      for (const k of [0, 1]) gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0 + k, gl.TEXTURE_2D, textures[i + k], 0);
      gl.drawBuffers([gl.COLOR_ATTACHMENT0, gl.COLOR_ATTACHMENT1]);
      return f;
    });
    depth = gl.createRenderbuffer();
    gl.bindFramebuffer(gl.FRAMEBUFFER, frames[0]);
    gl.bindRenderbuffer(gl.RENDERBUFFER, depth);
    gl.renderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, n, n);
    gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, depth);
  };
  canvas.addEventListener("webglcontextlost", () => { lost = true; });

  const dog = {
    canvas, x: -9, y: FLOOR, hop: 0, puff: [0, 0],
    get lost() { return lost; },
    state: () => text(rust.state()),
    sense: (o, width) => rust.sense(o.on ? 1 : 0, o.x, dog.y, o.age, width, .9, 0, o.mood, 1, o.eye[0], o.eye[1], o.leash),
    tap: () => rust.event(0, 0), call: () => rust.event(1, 0), bow: () => rust.event(4, 0),
    jump: (x, y = FLOOR) => rust.jump(x, y),
    put(x, y = FLOOR) { rust.put(x, y); dog.x = x; dog.y = y; },
    step(dt) {
      const p = rust.step(dt);
      pose = new Float32Array(rust.memory.buffer, p, rust.len());
      dog.x = pose[0]; dog.y = pose[1]; dog.hop = pose[2]; dog.puff = [pose[4], pose[5]];
    },
    draw(n) {
      if (!pose || lost || pose.buffer !== rust.memory.buffer) return;
      resize(n);
      // First a coarse look, one cell per skin: how far ahead each tile of 8 x 8 can start.
      const c = n / TILE, tile = span / c, seen = [];
      gl.clearColor(0, 0, 0, 0); gl.clearDepth(1); gl.disable(gl.BLEND); gl.disable(gl.DEPTH_TEST);
      for (const i of [0, 1, 2, 3]) bind(i, null);
      gl.bindFramebuffer(gl.FRAMEBUFFER, frames[2]); gl.clear(gl.COLOR_BUFFER_BIT); gl.enable(gl.SCISSOR_TEST);
      let at = 18;
      parts.forEach((s, i) => {
        const [x0, y0, x1, y1, z0, z1] = pose.subarray(at, at + 6), uniforms = at + 6;
        at = uniforms + s.size;
        const cx = i % 4 * c, cy = (i >> 2) * c;
        seen.push([s, cx, cy]);
        gl.useProgram(s.program); gl.uniform1i(s.G, 0);
        gl.uniform4fv(s.U, pose, uniforms, s.size);
        gl.uniform4fv(s.F0, pose, 6, 4); gl.uniform4fv(s.F1, pose, 10, 4); gl.uniform4fv(s.F2, pose, 14, 4);
        gl.uniform2f(s.R, z0, z1); gl.uniform4f(s.Q, x0, y0, x1, y1); gl.uniform1f(s.span, span);
        gl.uniform1f(s.grow, tile); gl.uniform4f(s.T, 0, 0, 0, tile * .7072);
        gl.viewport(cx, cy, c, c); gl.scissor(cx, cy, c, c); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      });
      gl.disable(gl.SCISSOR_TEST); gl.viewport(0, 0, n, n);
      gl.bindFramebuffer(gl.FRAMEBUFFER, frames[0]); gl.enable(gl.DEPTH_TEST); gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
      bind(0, textures[5]);
      for (const [s, cx, cy] of seen) {
        gl.useProgram(s.program); gl.uniform1f(s.grow, 0); gl.uniform4f(s.T, TILE, cx, cy, 0);
        gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      }
      gl.disable(gl.DEPTH_TEST);
      bind(0, textures[0]); bind(1, textures[1]); bind(2, null); bind(3, null);
      gl.bindFramebuffer(gl.FRAMEBUFFER, frames[1]); gl.clear(gl.COLOR_BUFFER_BIT);
      gl.useProgram(edges); gl.uniform1f(edges.u, n / span); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      bind(2, textures[2]); bind(3, textures[3]);
      gl.bindFramebuffer(gl.FRAMEBUFFER, null); gl.clear(gl.COLOR_BUFFER_BIT);
      gl.useProgram(finish); gl.uniform1f(finish.u, n / span); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    },
    close() { const x = gl.getExtension("WEBGL_lose_context"); if (x) x.loseContext(); },
  };
  return dog;
}

/* ---------- the first screen ---------- */

/* gone is called when it ends by itself. What comes back has hold(on), for the page's Pause button. */
export async function start(hero, gone = () => {}) {
  const $ = s => hero.querySelector(s), box = $(".h3g"), acts = $(".acts"), talk = $(".trip"), phone = $(".dev");
  const bubbles = hero.querySelectorAll("[data-at]");
  const dog = await openDog(new URL(hero.dataset.dog, document.baseURI), now() | 1);
  const color = getComputedStyle(hero), CREAM = color.getPropertyValue("--c-cream"), INK = color.getPropertyValue("--c-ink"), DUST = color.getPropertyValue("--muted");
  const LIGHT = { working: color.getPropertyValue("--working"), blocked: color.getPropertyValue("--blocked"), done: color.getPropertyValue("--done") };

  const canvas = document.createElement("canvas"), g = canvas.getContext("2d"), hint = document.createElement("div");
  canvas.className = "herd-c"; hint.className = "herd-h";
  for (const el of [canvas, hint]) { el.setAttribute("aria-hidden", "true"); hero.append(el); }
  hero.classList.add("herd");

  // Lengths on the page are in pixels from the hero's corner; the dog's and the flock's are in widths of the dog.
  let W = 0, H = 0, z = 100, left = 0, right = 0, floor = 0, low = false, at = {};
  const place = el => {
    const a = el.getBoundingClientRect(), h = hero.getBoundingClientRect();
    return { l: a.left - h.left, r: a.right - h.left, t: a.top - h.top, b: a.bottom - h.top, w: a.width };
  };
  const written = el => { const words = document.createRange(); words.selectNodeContents(el); return place(words); }; // its lines, not its box
  const wide = () => (right - left) / z, stage = () => X(at.stage), X = x => (x - left) / z, Y = y => (y - floor) / z + FLOOR;
  const fold = () => innerHeight - hero.getBoundingClientRect().top; // the window's lower edge

  /* The dog stands in front of the talk and the phone, on the lower edge of what is in sight, down to the
     foot of the first screen. Beside the talk it runs below the two buttons; its ears may pass behind them. */
  const goal = () => {
    const f = fold(), y = Math.min(H - 8, Math.max(f - 5, at.beside ? 0 : at.acts.b + z * .98));
    // A low window ends above that ground: until you scroll, only the dog's eyes show over the edge.
    low = !began && y > f + 2 && (at.phone.w > 0 ? f > at.phone.t + z * .8 : f > at.acts.b + 4);
    return low ? f - 2 : y;
  };
  // The ground, and how far left it is free: no words and no button may stand where the dog would.
  const ground = y => {
    floor = y; left = at.l;
    if (at.beside) for (const [list, spare] of [[at.words, 0], [at.buttons, z * TUCK]])
      for (const el of list) if (el.b - spare > floor - z * TALL) left = Math.max(left, el.r + z * .05);
  };
  const measure = () => {
    W = hero.clientWidth; H = hero.clientHeight; z = Math.min(W * .3, innerHeight * .19, 150);
    const wrap = place(box), top = hero.getBoundingClientRect().top + scrollY, text = [...acts.parentElement.children].filter(el => el !== acts);
    at = { acts: place(acts), buttons: [...acts.children].map(place), words: text.map(written), phone: place(phone), talk: place(talk) };
    at.beside = place(bubbles[0]).l > at.acts.r;
    // Where a little less of it is enough to pass below the buttons, the dog is that much smaller.
    const room = Math.min(H - 8, innerHeight - top - 5) - at.acts.b, fits = room / (TALL - TUCK) - .1; // a hair less, so that rounding cannot decide it
    if (at.beside && fits > 84) z = Math.min(z, fits);
    z = Math.max(84, z);
    at.l = 4; right = W - 4;
    at.stage = Math.min(right, wrap.r + z * .5); // the opening plays beside the phone, however wide the screen
    ground(goal());
    const r = Math.min(2, devicePixelRatio || 1);
    canvas.width = Math.round(W * r); canvas.height = Math.round(H * r);
  };
  // Runs f, which may move or scale the ground, and leaves everyone where they stood on the page. An agent
  // whose place is no longer free slides from there to the nearest that is.
  const stay = f => {
    const was = { left, z, stage: stage(), x: dog.x };
    f();
    const to = x => (was.left + x * was.z - left) / z;
    pen += stage() - was.stage;
    for (const s of flock) { const x = to(s.x + s.off); s.x = clamp(x, .66, wide() - .66); s.off = x - s.x; if (s.roam) s.roam = clamp(to(s.roam), .7, wide() - .7); }
    return to(was.x);
  };

  /* ---------- the flock ---------- */
  let flock = [], pen = 0, split = false;
  const R = .165; // an agent's radius
  const cheer = () => flock.forEach((s, i) => { s.cheer = .05 + i * .08; s.state = "done"; s.back = 3; });
  const graze = dt => { // they keep apart and make way for the dog
    const n = done ? wide() : stage();
    for (const s of flock) {
      const d = s.x - dog.x, near = Math.abs(d), scare = dog.hop < .12 && near < .78 && !s.stay ? 1 - near / .78 : 0;
      let want = scare ? (played || done ? Math.sign(d || 1) * .8 : 1) * (1.2 + 3.4 * scare) : 0;
      if (!scare && s.roam) {
        want = clamp((s.roam - s.x) * 3, -.7, .7);
        if (Math.abs(s.roam - s.x) < .05 || played) s.roam = 0;
      }
      if (!scare && !done && s.x > pen && s.x < pen + .1) want = .3;
      for (const o of flock) if (o !== s) {
        const e = s.x - o.x;
        if (Math.abs(e) < R * 2) want += Math.sign(e || s.i - o.i) * (1 - Math.abs(e) / R / 2) * 2.2;
      }
      s.v += (want - s.v) * Math.min(1, dt * (Math.abs(want) > Math.abs(s.v) ? 14 : 5));
      if (Math.abs(s.v) < .02) s.v = 0;
      const x = s.x + s.v * dt;
      s.x = clamp(x, .66, n - .66); // the dog can always get behind them
      if (s.x !== x) s.v = 0;
      s.off = Math.abs(s.off) < .01 ? 0 : s.off * Math.exp(-7 * dt);
      const runs = Math.abs(s.v) > .15;
      s.step += dt * (runs ? 7 + Math.abs(s.v) * 3 : 1.3);
      if (runs) s.face = Math.sign(s.v);
      if (s.cheer > 0 && (s.cheer -= dt) <= 0) s.up = 1.7;
      if (s.back > 0 && (s.back -= dt) <= 0 && s.state === "done") s.state = "working";
      s.hop += s.up * dt; s.up -= 9 * dt;
      if (s.hop < 0 && s.up < 0) s.hop = s.up = 0;
    }
    if (!done || !flock.length) return;
    // Broken up, and brought together again by your hand: they cheer and the dog bows.
    const xs = flock.map(s => s.x), spread = Math.max(...xs) - Math.min(...xs), close = flock.length * .33;
    if (spread > close + .45) split = true;
    if (split && spread < close + .05 && landed() && Math.abs(dog.x - xs.reduce((a, b) => a + b) / xs.length) > close * .4) { split = false; cheer(); dog.bow(); }
  };
  const FACE = {
    working: [[[-.28, -.17], [-.08, 0], [-.28, .17]], [[.06, .17], [.3, .17]]], // >_
    blocked: [[[-.17, -.14], [-.1, -.25], [.06, -.27], [.17, -.16], [.13, -.03], [0, .05]], [[0, .24], [0, .25]]], // ?
    done: [[[-.25, .01], [-.07, .18], [.27, -.17]]], // a tick
  };
  const drawAgent = s => {
    const r = R * z, runs = Math.abs(s.v) > .15, x = left + (s.x + s.off) * z;
    const y = floor - s.hop * z - (runs ? Math.abs(Math.sin(s.step)) * r * .22 : 0) - r * .34, fat = 1 + (runs ? .05 * Math.sin(s.step * 2) : .02 * Math.sin(s.step));
    shadow(x, floor, r * 1.05, r * .2);
    g.save(); g.translate(x, y); g.rotate(runs ? s.face * (.07 + .06 * Math.sin(s.step)) : 0); g.scale(fat, 2 - fat);
    g.fillStyle = INK;
    for (const o of [-1, 1]) g.fillRect(o * r * .42 - r * .1 + (runs ? Math.sin(s.step + o) * r * .16 : 0), -r * .1, r * .2, r * .42);
    g.fillStyle = CREAM; g.beginPath();
    for (let i = 0; i < 9; i++) {
      const a = i / 9 * 6.283, cx = Math.cos(a) * r * .74, cy = Math.sin(a) * r * .62 - r * .82;
      g.moveTo(cx + r * .32, cy); g.arc(cx, cy, r * .32, 0, 7);
    }
    g.ellipse(0, -r * .82, r * .8, r * .7, 0, 0, 7); g.fill();
    // The face is a small terminal, lit in the colour of the agent's state: at work, waiting for you, done.
    s.turn += (s.face * .2 - s.turn) * .2;
    g.translate(s.turn * r, -r * .8); g.fillStyle = INK; g.beginPath();
    for (const o of [-1, 1]) g.ellipse(o * r * .6, -r * .3, r * .2, r * .11, o * .5, 0, 7);
    g.fill(); g.beginPath(); g.roundRect(-r * .54, -r * .43, r * 1.08, r * .86, r * .3); g.fill();
    g.strokeStyle = LIGHT[s.state]; g.lineWidth = Math.max(1.6, r * .13); g.lineCap = g.lineJoin = "round"; g.beginPath();
    for (const line of FACE[s.state]) line.forEach(([a, b], i) => g[i ? "lineTo" : "moveTo"](a * r, b * r));
    g.stroke(); g.restore();
  };
  const shadow = (x, y, a, b) => { g.fillStyle = "rgba(0,0,0,.34)"; g.beginPath(); g.ellipse(x, y, a, b, 0, 0, 7); g.fill(); };

  /* ---------- the opening, as a script: each yield waits so many seconds, or until something is so ---------- */
  let play = null, wait = 0, clock = 0; // the script that runs, what it waits for, and since when
  let began = false, done = false, played = false, lurks = false;
  let sunk = 0, sinkTo = 0, sinkBy = 14, edge = null; // how far the dog is below the edge that hides it
  let lead = null, look = null; // where the script sends the dog, and where it has it look
  const landed = () => dog.state() !== "hop", touched = () => dog.puff[1] > .5 || landed();
  function* roundUp() {
    if (lurks) { sinkTo = 1.06; sinkBy = 24; yield .22; }
    const n = stage(), k = n > 4.2 ? 5 : n > 3.2 ? 4 : 3, o = Math.max(0, n - 4.8);
    pen = n - .66 - (k - 1) * R * 2 - .08;
    flock = Array.from({ length: k }, (_, i) => ({
      i, x: i ? n - .7 - (n - o - 2.15) * (1 - (i - .5) / (k - 1)) + (i % 2 ? .07 : -.05) : o + 1.15,
      v: 0, off: 0, step: i * 1.7, hop: 0, up: 0, face: i % 2 ? 1 : -1, turn: 0, stay: false, roam: 0, cheer: 0, state: "working", back: 0,
    }));
    // Two ears and two eyes over the edge; then up, over the nearest one, and in behind the rest.
    const [stray, ...rest] = flock, home = list => list.every(s => s.x > pen);
    edge = floor; sunk = sinkTo = 1.06; dog.put(o + .5); yield .4;
    sinkTo = .42; sinkBy = 10; look = [n, .4]; yield .7;
    stray.stay = true; stray.state = "blocked"; dog.jump(Math.min(stray.x + .85, n - .5)); yield .1;
    sinkTo = 0; sinkBy = 24; look = null; yield .07;
    edge = null; yield touched;
    stray.up = 1.6; yield .2;
    yield t => { lead = Math.min(pen + .05, Math.min(...rest.map(s => s.x)) - .1); return home(rest) || t > 3; };
    lead = null; look = [stray.x, .8]; yield .55; // one is missing
    look = null; dog.jump(Math.max(.45, stray.x - .62)); yield landed;
    stray.stay = false; yield .1;
    yield t => { lead = Math.min(pen - .1, stray.x - .1); return home([stray]) || t > 3.5; };
    lead = null; cheer(); yield .25;
    dog.bow(); done = true;
    // Nobody has played yet: one of them slips away, the dog looks at it, then at you.
    yield 2.2;
    const away = flock.reduce((a, b) => a.x < b.x ? a : b), far = Math.min(1.5, n * .35);
    away.state = "blocked"; away.roam = clamp(away.x + (away.x > n / 2 ? -far : far), .7, n - .7); look = [away.roam, .8]; tell(true); yield 1.3;
    look = null; yield 5;
    tell(false);
  }
  const run = dt => {
    clock += dt;
    for (let i = 0; i < 4 && play && (typeof wait === "function" ? wait(clock) : clock >= wait); i++) {
      const next = play.next();
      clock = 0; wait = next.value;
      if (next.done) play = null;
    }
  };
  const tell = on => { hint.classList.toggle("on", on); };
  const mouse = matchMedia("(hover:hover)").matches;
  hint.textContent = mouse ? hero.dataset.mouse : hero.dataset.touch;

  /* ---------- the pointer ---------- */
  let point = null, seen = -1e9, press = null;
  const follow = e => {
    if (held) return;
    const h = hero.getBoundingClientRect();
    point = [e.clientX - h.left, e.clientY - h.top]; seen = now();
    if (done && play) { play = look = null; tell(false); } // the visitor's turn
    stir();
  };
  const call = e => {
    follow(e);
    if (held || !done || e.target.closest("a,button")) return;
    const dx = X(point[0]) - dog.x, dy = Y(point[1]) - dog.y;
    played = true;
    if (Math.abs(dx) < .34 && dy > -.86 && dy < .08) dog.tap(); else dog.call();
  };
  const on = {
    pointerdown(e) { if (e.pointerType === "mouse") call(e); else if (e.isPrimary) press = { x: e.clientX, y: e.clientY, drag: false }; },
    pointermove(e) {
      if (e.pointerType === "mouse") return follow(e);
      if (!press || !e.isPrimary) return;
      if (Math.abs(e.clientX - press.x) > 8) press.drag = true;
      if (press.drag) follow(e);
    },
    pointerup(e) {
      if (e.pointerType === "mouse" || !press || !e.isPrimary) return;
      if (press.drag) follow(e); else if (Math.abs(e.clientY - press.y) < 9) call(e);
      press = null;
    },
    pointercancel() { press = null; }, // the page scrolls
    pointerleave(e) { if (e.pointerType === "mouse") seen = Math.min(seen, now() - 2700); },
  };
  for (const k in on) hero.addEventListener(k, on[k]);

  /* ---------- a frame ---------- */
  let last = 0, rolled = 0, scrolled = scrollY, slow = 0, q = 1, idle = 0, held = false, visible = false, dust = [], frame = 0;
  // You scrolled: once the page rests, they all hop to the new ground.
  const move = y => {
    const d = (y - floor) / z, x = stay(() => ground(y));
    dog.put(x, FLOOR - d); dog.jump(clamp(x, .42, wide() - .42));
    flock.forEach((s, i) => { s.hop = d; s.up = d > 0 ? 1.2 + i * .12 : Math.sqrt(18 * (-d + .12 + i * .02)); });
  };
  const mood = age => { // it acts out the talk while the clip runs: asks, listens for the yes, answers
    const v = $("video");
    if (!done || play || age < 1.6 || !v || v.paused) return 0;
    const t = v.currentTime;
    return t < 1.2 ? 0 : t < 4.7 ? 3 : t < 6.6 ? 1 : t < 8.8 ? 4 : 0;
  };
  const step = (dt, ms) => {
    if (scrollY !== scrolled) { scrolled = scrollY; rolled = ms; }
    const rests = ms - rolled > 170;
    if (!began) {
      if (rests) ground(goal());
      const inSight = rests && floor <= fold() + 6 && floor + hero.getBoundingClientRect().top > z;
      if (low && inSight) {
        if (!lurks) { lurks = true; sunk = 1.06; sinkBy = 7; dog.put(at.phone.w ? X(at.phone.l + at.phone.w / 2) : wide() * .6); }
        edge = floor + 5; sinkTo = .4;
      } else if (inSight) { began = true; ground(goal()); play = roundUp(); }
      else if (lurks) sinkTo = 1.06;
      else return;
    } else if (done && rests && landed() && dog.state() !== "leap" && Math.abs(goal() - floor) > 8) move(goal());
    if (play) run(dt);
    sunk += (sinkTo - sunk) * Math.min(1, dt * sinkBy);

    const n = wide(), free = clamp(dog.x, .42, n - .42);
    if (began && edge === null && landed() && dog.state() !== "leap" && Math.abs(free - dog.x) > .05) dog.jump(free); // the window shrank in its bow
    const age = (ms - seen) / 1e3, sense = { on: !!point, x: dog.x, eye: [0, 0], age, leash: played ? .3 : .7, mood: mood(age) };
    if (point) { sense.eye = [X(point[0]), Y(point[1])]; sense.x = clamp(sense.eye[0], .42, n - .42); }
    if (play || !began) { // the script has the dog; it may still glance at you
      sense.leash = 99;
      if (look) Object.assign(sense, { on: true, eye: look, x: dog.x, age: .1 });
      else if (lead !== null) Object.assign(sense, { on: true, x: Math.max(.42, lead), eye: [lead + .3, .5], age: .1, leash: -.1 });
      else if (age > 1.5) sense.on = false;
    }
    dog.sense(sense, n); dog.step(dt); graze(dt);
    if (done && !play && dog.state() === "go") played = true;
    idle = dog.state() === "sleep" ? idle + dt : 0;
  };
  const draw = dt => {
    const dpr = canvas.width / W, size = z * WIDE;
    dog.draw(Math.round(Math.min(700, size * Math.max(2, dpr * 1.25)) * q / 16) * 16);
    const x = left + dog.x * z, y = floor + (dog.y - FLOOR) * z;
    g.setTransform(dpr, 0, 0, dpr, 0, 0); g.clearRect(0, 0, W, H); g.imageSmoothingQuality = "high";
    if (!began && !lurks) return;
    for (let i = 0; i < dog.puff[1] * 6; i++) dust.push({ x: x - dog.puff[0] * z * .12, y, vx: -dog.puff[0] * 50 + (Math.random() - .5) * 50, vy: -8 - Math.random() * 20, r: z * (.02 + Math.random() * .025), t: 0 });
    const behind = s => Math.abs(s.x - dog.x) > .3 || s.x < pen - .1;
    flock.filter(behind).forEach(drawAgent);
    if (sunk < .05) shadow(x, y - 1, z * .3 * Math.max(.2, 1 - dog.hop), z * .055);
    dust = dust.filter(p => (p.t += dt) < .45);
    g.fillStyle = DUST;
    for (const p of dust) {
      p.x += p.vx * dt; p.y += p.vy * dt; g.globalAlpha = (1 - p.t / .45) * .4;
      g.beginPath(); g.arc(p.x, p.y, p.r * (.6 + p.t * 1.6), 0, 7); g.fill();
    }
    g.globalAlpha = 1; g.save();
    if (edge !== null) { g.beginPath(); g.rect(0, 0, W, edge); g.clip(); }
    g.drawImage(dog.canvas, x - size / 2, y + (sunk - dog.hop) * z - size * .92, size, size); g.restore();
    flock.filter(s => !behind(s)).forEach(drawAgent);
    if (hint.classList.contains("on")) {
      const half = hint.offsetWidth / 2, hx = clamp(x, half + 12, W - half - 12);
      hint.style.transform = "translate(" + (hx - half).toFixed(1) + "px," + (y - (dog.hop + .98) * z - hint.offsetHeight).toFixed(1) + "px)";
      hint.style.setProperty("--tip", (x - hx + half).toFixed(1) + "px");
    }
  };
  const tick = ms => {
    frame = 0;
    const gap = ms - last, dt = clamp(gap / 1e3, .001, .05);
    last = ms;
    if (dog.lost) return stop();
    step(dt, ms);
    if (began || lurks) draw(dt);
    // A slow machine gets a smaller drawing; one that still cannot keep up gets the page without the dog.
    if (began && gap < 1000) slow += ((gap > (q > .5 ? 24 : 70) ? 1 : 0) - slow) * .04;
    if (slow > .6) { if (q <= .5) return stop(); q *= .8; slow = .2; }
    if (idle < 4) wake();
  };
  const wake = () => { if (!frame && visible && !held) { if (now() - last > 200) last = now(); frame = requestAnimationFrame(tick); } };
  // Something happened. Even asleep it gets the frames to see it through: a scroll has to rest before they hop.
  const stir = () => { idle = 0; wake(); };

  const still = matchMedia("(prefers-reduced-motion:reduce)"), sight = new IntersectionObserver(es => { visible = es[es.length - 1].isIntersecting; stir(); });
  const refit = () => {
    const x = stay(measure), free = clamp(x, .42, wide() - .42);
    if (began && !held && Math.abs(free - x) > .05) { dog.put(x); dog.jump(free); }
    else if (Math.abs(free - dog.x) > .001) dog.put(free);
    if (held && (began || lurks)) { for (const s of flock) s.off = 0; dog.step(.001); draw(0); } // a canvas with a new size is empty
    stir();
  };
  // Beside the talk its size and its room hang on the window's height, which the hero's box does not tell.
  // Under a finger that height changes as the browser's bars come and go, and must not disturb it.
  const sized = new ResizeObserver(refit), squeezed = () => { if (at.beside && mouse) refit(); };
  const hold = on => { held = on; press = null; stir(); };
  const calmed = () => { if (still.matches) stop(); };
  function stop() {
    cancelAnimationFrame(frame); visible = false; held = true;
    sight.disconnect(); sized.disconnect(); removeEventListener("scroll", stir); removeEventListener("resize", squeezed); still.removeEventListener("change", calmed);
    for (const k in on) hero.removeEventListener(k, on[k]);
    canvas.remove(); hint.remove(); hero.classList.remove("herd"); dog.close(); gone();
  }
  measure();
  sight.observe(hero); sized.observe(hero); still.addEventListener("change", calmed);
  addEventListener("scroll", stir, { passive: true }); addEventListener("resize", squeezed);
  return { dog, tick, stop, hold, state: () => ({ began, done, played, low, lurks, floor, left, right, stage: at.stage, z, W, H, acts: at.acts, buttons: at.buttons, x: dog.x, y: dog.y, dog: dog.state(), flock: flock.map(s => +(s.x + s.off).toFixed(2)), hint: hint.classList.contains("on"), q }) };
}
