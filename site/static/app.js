/* sheepdog site. No dependencies. The HTML is the finished frame: without this file, with reduced motion,
   or with Pause, every scene shows its complete last state. JS only rewinds a scene and plays it. */
(function () {
  "use strict";
  var d = document, h = d.documentElement, KEY = "sd-motion-paused";
  var anim = h.classList.contains("anim");
  var IO = "IntersectionObserver" in window;
  function $(s, r) { return (r || d).querySelector(s); }
  function $$(s, r) { return Array.prototype.slice.call((r || d).querySelectorAll(s)); }
  function store(k, v) {
    try {
      if (v === undefined) return sessionStorage.getItem(k);
      if (v === null) sessionStorage.removeItem(k); else sessionStorage.setItem(k, v);
    } catch (e) { return null; }
  }
  function reflow(el) { if (el.getBoundingClientRect) el.getBoundingClientRect(); }
  function seen(entry) { // playing needs 30% of the element, or 40% of the viewport for tall ones
    return entry.isIntersecting && (entry.intersectionRatio >= 0.3 || entry.intersectionRect.height >= 0.4 * window.innerHeight);
  }
  var paused = store(KEY) === "1";
  var scenes = [], hero = null, factory = null, vids = [];

  /* ---------- global motion control ---------- */
  var motionBtns = $$("[data-motion]");
  function paintMotion() {
    motionBtns.forEach(function (b) {
      b.hidden = !anim;
      b.classList.toggle("is-paused", paused);
      var l = $("[data-motion-label]", b);
      if (l) l.textContent = b.getAttribute(paused ? "data-play" : "data-pause");
    });
  }
  function setPaused(p) {
    paused = p;
    store(KEY, p ? "1" : null);
    paintMotion();
    if (p) {
      scenes.forEach(function (s) { s.finish(); });
      if (hero) hero.rest();
      if (factory) factory.finish();
      vids.forEach(function (v) { v.pause(); });
    } else {
      if (hero) hero.resume();
      syncVideos();
    }
  }
  motionBtns.forEach(function (b) { b.addEventListener("click", function () { setPaused(!paused); }); });
  paintMotion();

  /* ---------- copy ---------- */
  var status = $("[data-copied]");
  function say(ok) {
    if (!status) return;
    status.textContent = "";
    setTimeout(function () { status.textContent = status.getAttribute(ok ? "data-ok" : "data-fail") || ""; }, 30);
  }
  function selectText(el) {
    var r = d.createRange(); r.selectNodeContents(el);
    var s = window.getSelection(); s.removeAllRanges(); s.addRange(r);
  }
  $$("[data-copy]").forEach(function (b) {
    b.hidden = false;
    b.addEventListener("click", function () {
      var el = d.getElementById(b.getAttribute("data-copy"));
      if (!el) return;
      var text = el.innerText.replace(/^\$ /gm, "").trim();
      function done(ok) {
        if (!ok) selectText(el);
        b.classList.add(ok ? "ok" : "no");
        setTimeout(function () { b.classList.remove("ok", "no"); }, 1600);
        say(ok);
      }
      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(function () { done(true); }, function () { done(false); });
      } else {
        selectText(el);
        var ok = false;
        try { ok = d.execCommand("copy"); } catch (e) { ok = false; }
        done(ok);
      }
    });
  });

  /* ---------- GitHub: star count and latest release, cached for the session, silent on failure ---------- */
  var API = "https://api.github.com/repos/kccarlos/herdr-sheepdog";
  function cached(key, url, pick, cb) {
    var v = store(key);
    if (v) { try { cb(JSON.parse(v)); return; } catch (e) { /* refetch */ } }
    if (!window.fetch) return;
    fetch(url, { headers: { Accept: "application/vnd.github+json" } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (j) { if (!j) return; var p = pick(j); store(key, JSON.stringify(p)); cb(p); })
      .catch(function () {});
  }
  var starEls = $$("[data-stars]");
  if (starEls.length) {
    cached("sd-repo", API, function (j) { return { s: j.stargazers_count }; }, function (p) {
      if (typeof p.s !== "number" || p.s < 100) return;
      var t = p.s >= 1000 ? (p.s / 1000).toFixed(p.s >= 10000 ? 0 : 1).replace(/\.0$/, "") + "k" : String(p.s);
      starEls.forEach(function (e) { e.textContent = t; e.hidden = false; });
    });
  }
  var latest = $("[data-latest]");
  if (latest) {
    cached("sd-release", API + "/releases/latest", function (j) { return { t: j.tag_name, p: j.published_at }; }, function (p) {
      if (!p.t || !/^v[\d.]+$/.test(p.t)) return;
      var date = "";
      try { date = new Date(p.p).toLocaleDateString("en", { year: "numeric", month: "short", day: "numeric" }); } catch (e) { date = ""; }
      latest.textContent = "Latest: " + p.t + (date ? " · " + date : "");
    });
  }

  /* ---------- menu: closes on link tap, Escape and outside click ---------- */
  var menu = $("[data-menu]");
  if (menu) {
    $$("a", menu).forEach(function (a) { a.addEventListener("click", function () { menu.open = false; }); });
    d.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && menu.open) { menu.open = false; $("summary", menu).focus(); }
    });
    d.addEventListener("click", function (e) { if (menu.open && !menu.contains(e.target)) menu.open = false; });
  }

  /* ---------- nav Install: ghost while another orange button is on screen (hero, install, close) ---------- */
  var navcta = $("[data-navcta]"), heroCta = $("[data-herocta]");
  var accents = [heroCta, $("#install"), $("section.end")].filter(Boolean);
  function navPrimary(on) { if (navcta) { navcta.classList.toggle("p", on); navcta.classList.toggle("g", !on); } }
  if (navcta && heroCta && IO) {
    var ao = new IntersectionObserver(function (es) {
      es.forEach(function (e) { e.target._acc = e.isIntersecting; });
      navPrimary(!accents.some(function (a) { return a._acc; }));
    });
    accents.forEach(function (a) { ao.observe(a); });
  } else navPrimary(!heroCta);

  /* ---------- film dialog ---------- */
  var film = $("#film");
  if (film && film.showModal) {
    var fv = $("video", film), opener = null;
    $$("[data-film]").forEach(function (a) {
      a.addEventListener("click", function (e) {
        e.preventDefault();
        opener = a;
        if (!fv.getAttribute("src")) fv.src = fv.getAttribute("data-src");
        film.showModal();
        var p = fv.play(); if (p && p.catch) p.catch(function () {});
      });
    });
    $("[data-close]", film).addEventListener("click", function () { film.close(); });
    film.addEventListener("click", function (e) { if (e.target === film) film.close(); });
    film.addEventListener("close", function () { fv.pause(); if (opener) opener.focus(); });
  }

  /* ---------- scenes: data-in / data-out / data-hot steps, finished frame by default ---------- */
  function Scene(el) {
    var n = +el.getAttribute("data-steps"), ms = +el.getAttribute("data-step-ms") || 900;
    var ins = $$("[data-in]", el), outs = $$("[data-out]:not([data-in])", el), hots = $$("[data-hot]", el);
    var con = $(".console", el), rows = $$(".row[data-y]", el), rp = $("[data-replay]", el);
    var timer = 0, played = false, live = false;
    rows.forEach(function (r) { r._y = r.style.getPropertyValue("--y"); r._s = r.getAttribute("data-state"); });
    function setRow(r, y, s) {
      r.style.setProperty("--y", y);
      if (r.getAttribute("data-state") !== s) {
        r.setAttribute("data-state", s);
        var t = $(".st", r); if (t && con) t.textContent = con.getAttribute("data-l-" + s) || t.textContent;
      }
    }
    function set(k, hot) {
      ins.forEach(function (e) {
        var a = +e.getAttribute("data-in"), o = e.hasAttribute("data-out") ? +e.getAttribute("data-out") : Infinity, v = k >= a && k < o;
        if (e.hasAttribute("data-out")) e.classList.toggle("on", v); else e.classList.toggle("off", !v);
      });
      outs.forEach(function (e) { e.classList.toggle("on", k < +e.getAttribute("data-out")); });
      hots.forEach(function (e) {
        e.classList.remove("hot");
        if (hot && +e.getAttribute("data-hot") === k) { reflow(e); e.classList.add("hot"); }
      });
      rows.forEach(function (r) {
        if (k >= n) setRow(r, r._y, r._s);
        else setRow(r, r.getAttribute("data-y").split(",")[k], r.getAttribute("data-st").split(",")[k]);
      });
    }
    function stop() { clearTimeout(timer); timer = 0; live = false; }
    function finish() { stop(); set(n, false); if (rp) rp.hidden = !anim || !played; }
    function play() {
      if (!anim || paused) return;
      stop(); played = true; live = true;
      if (rp) rp.hidden = true;
      set(0, false);
      var k = 0;
      (function next() {
        timer = setTimeout(function () { k++; set(k, true); if (k < n) next(); else { live = false; if (rp) rp.hidden = false; } }, k ? ms : 500);
      })();
    }
    if (rp) rp.addEventListener("click", function () { if (paused) setPaused(false); play(); });
    // rewind only what is still below the fold, so nothing on screen flashes back
    if (anim && !paused) {
      var r = el.getBoundingClientRect();
      if (r.height && r.top > window.innerHeight) set(0, false);
    }
    if (IO) {
      new IntersectionObserver(function (es) {
        es.forEach(function (e) {
          if (seen(e)) { if (!played && anim && !paused) play(); }
          else if (!e.isIntersecting && live) finish();
        });
      }, { threshold: [0, 0.3, 0.6] }).observe(el);
    }
    return { finish: function () { if (live || played) finish(); else set(n, false); } };
  }
  $$("[data-scene]").forEach(function (el) { scenes.push(Scene(el)); });

  /* ---------- hero film: plays twice while visible, then rests on the whole conversation ---------- */
  var fig = $("[data-hero]");
  if (fig) hero = (function () {
    var v = $("video", fig), lis = $$(".beatlist li", fig), cue = $(".cue-t", fig);
    var rest = +v.getAttribute("data-rest") || 10.3, pass = 0, rested = true, inview = false, cur = -1, started = false, last = 0;
    function load() { if (!v.getAttribute("src")) v.src = v.getAttribute("data-src"); }
    function beat(t, force) {
      var idx = 0;
      lis.forEach(function (li, i) { if (t >= +li.getAttribute("data-at")) idx = i; });
      var playing = anim && !rested && !v.paused;
      lis.forEach(function (li, i) {
        var b = $("button", li);
        li.classList.toggle("ahead", i > idx);
        if (i === idx) b.setAttribute("aria-current", "step"); else b.removeAttribute("aria-current");
        if (i === idx && (force || idx !== cur || playing !== li.classList.contains("playing"))) {
          li.classList.remove("playing");
          li.style.setProperty("--dur", li.getAttribute("data-len") + "s");
          li.style.setProperty("--off", -(t - +li.getAttribute("data-at")) + "s");
          if (playing) { reflow(li); li.classList.add("playing"); }
        } else if (i !== idx) li.classList.remove("playing");
      });
      if (idx !== cur && cue) cue.textContent = lis[idx].getAttribute("data-cue");
      cur = idx;
      fig.classList.toggle("vpaused", !playing);
    }
    function toRest() {
      rested = true;
      v.pause();
      if (v.getAttribute("src")) { try { v.currentTime = rest; } catch (e) { /* not seekable yet */ } }
      beat(rest, true);
    }
    function start() {
      if (!anim || paused) return;
      load(); pass = 0; rested = false; started = true; last = 0;
      try { v.currentTime = 0; } catch (e) { /* fine */ }
      var p = v.play(); if (p && p.catch) p.catch(function () { toRest(); });
    }
    v.addEventListener("playing", function () {
      if (!v._cut) { v._cut = true; v.classList.add("cut"); }
      beat(v.currentTime, true);
    });
    v.addEventListener("pause", function () { beat(v.currentTime, true); });
    v.addEventListener("waiting", function () { fig.classList.add("vpaused"); });
    v.addEventListener("ended", function () {
      if (anim && !paused && pass === 0) { pass = 1; v.currentTime = 0; v.play(); } else toRest();
    });
    function check() {
      var t = v.currentTime;
      if (t + 1 < last && pass === 0) pass = 1;
      last = t;
      if (anim && pass >= 1 && !rested && t >= rest - 0.2) { toRest(); return; }
      beat(t);
    }
    v.addEventListener("timeupdate", check);
    if (v.requestVideoFrameCallback) {
      (function frame() { v.requestVideoFrameCallback(function () { if (!v.paused) check(); frame(); }); })();
    }
    lis.forEach(function (li) {
      $("button", li).addEventListener("click", function () {
        var at = +li.getAttribute("data-at");
        load();
        if (anim && !paused) { rested = false; pass = 1; last = at; started = true; v.currentTime = at; v.play(); }
        else { try { v.currentTime = at; } catch (e) { /* not loaded yet */ } beat(at, true); }
      });
    });
    if (!anim) { v.controls = true; load(); }
    if (IO && anim) {
      new IntersectionObserver(function (es) {
        inview = seen(es[0]);
        if (inview) { if (!started) start(); else if (!rested && !paused && v.paused) v.play(); }
        else if (!v.paused) v.pause();
      }, { threshold: [0, 0.3, 0.6] }).observe(fig);
    }
    beat(rest, true);
    return {
      rest: toRest,
      resume: function () { if (inview) start(); else started = false; },
      hidden: function () { if (!v.paused) v.pause(); },
      shown: function () { if (inview && !rested && !paused) v.play(); }
    };
  })();

  /* ---------- story: the chapter in the middle of the screen drives the pinned phone ---------- */
  var story = $("[data-story]");
  if (story && IO) {
    var chn = $("[data-chn]", story), prog = $(".prog", story);
    var chaps = $$(".chap", story), so = null, sh = 0;
    function onChap(es) {
      es.forEach(function (e) {
        if (!e.isIntersecting) return;
        var i = +e.target.getAttribute("data-i");
        story.setAttribute("data-active", i);
        if (chn) chn.textContent = "0" + (i + 1);
        if (prog) prog.style.setProperty("--p", (i + 1) / 5);
      });
    }
    /* A 2 px band at the middle of the screen, in pixels from its height: rootMargin
       percentages can resolve against the width, which empties the band on wide screens. */
    function band() {
      var h = window.innerHeight;
      if (h === sh && so) return;
      sh = h;
      if (so) so.disconnect();
      var m = Math.max(0, Math.floor(h / 2) - 1);
      so = new IntersectionObserver(onChap, { rootMargin: "-" + m + "px 0px -" + Math.max(0, h - m - 2) + "px 0px" });
      chaps.forEach(function (c) { so.observe(c); });
    }
    band();
    var bt = 0;
    window.addEventListener("resize", function () { clearTimeout(bt); bt = setTimeout(band, 150); });
  }

  /* ---------- videos in Everywhere: only the visible tab's video loads; paused off-screen ---------- */
  var vio = null;
  function syncVideos() {
    vids.forEach(function (v) {
      var panel = v.closest("[role=tabpanel]");
      var shown = !panel || !panel.hidden;
      if (!shown) { if (!v.paused) v.pause(); return; }
      if (!anim) { if (!v.getAttribute("src")) { v.src = v.getAttribute("data-src"); v.controls = true; } return; }
      if (v._in && !paused) { if (!v.getAttribute("src")) v.src = v.getAttribute("data-src"); var p = v.play(); if (p && p.catch) p.catch(function () {}); }
      else if (!v.paused) v.pause();
    });
  }
  vids = $$("#everywhere video[data-src]");
  if (IO) {
    vio = new IntersectionObserver(function (es) { es.forEach(function (e) { e.target._in = e.intersectionRatio >= 0.25; }); syncVideos(); }, { threshold: [0, 0.25, 0.5] });
    vids.forEach(function (v) { vio.observe(v); });
  }

  /* ---------- tabs ---------- */
  var tablist = $("[role=tablist]");
  if (tablist) {
    var tabs = $$("[role=tab]", tablist), ind = $(".tind", tablist);
    tablist.hidden = false;
    // the panels become tab panels only when the tabs exist; without JS they are plain sections
    tabs.forEach(function (t) {
      var p = d.getElementById(t.getAttribute("aria-controls"));
      if (p) { p.setAttribute("role", "tabpanel"); p.setAttribute("aria-labelledby", t.id); }
    });
    function place(t) { if (ind) { ind.style.setProperty("--x", t.offsetLeft + "px"); ind.style.setProperty("--w", t.offsetWidth + "px"); } }
    function select(t, focus) {
      tabs.forEach(function (x) {
        var on = x === t, p = d.getElementById(x.getAttribute("aria-controls"));
        x.setAttribute("aria-selected", on); x.tabIndex = on ? 0 : -1;
        if (p) { p.hidden = !on; if (on && anim) { p.classList.remove("enter"); reflow(p); p.classList.add("enter"); } }
      });
      place(t);
      if (focus) { t.focus(); if (t.scrollIntoView) t.scrollIntoView({ block: "nearest", inline: "nearest" }); }
      syncVideos();
    }
    tabs.forEach(function (t, i) {
      t.addEventListener("click", function () { select(t, true); });
      t.addEventListener("keydown", function (e) {
        var j = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
        if (j === undefined) return;
        e.preventDefault(); select(tabs[(j + tabs.length) % tabs.length], true);
      });
    });
    select(tabs[0], false);
    window.addEventListener("resize", function () { place($("[aria-selected=true]", tablist)); });
    if (d.fonts && d.fonts.ready) d.fonts.ready.then(function () { place($("[aria-selected=true]", tablist)); });
  }

  /* ---------- small interactive panels (work under reduced motion too) ---------- */
  $$("[data-ap]").forEach(function (box) {
    var btns = $$("[data-apk]", box), rs = $$("[data-apr]", box), group = $(".apb", box);
    function pick(k) {
      btns.forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-apk") === k); });
      rs.forEach(function (r) { r.hidden = r.getAttribute("data-apr") !== k; });
    }
    if (group) group.hidden = false;
    btns.forEach(function (b) { b.addEventListener("click", function () { pick(b.getAttribute("data-apk")); }); });
    pick("you");
  });
  $$("[data-pa]").forEach(function (box) {
    var t = $(".tog", box);
    if (!t) return;
    t.hidden = false;
    t.addEventListener("click", function () {
      var on = t.getAttribute("aria-checked") !== "true";
      t.setAttribute("aria-checked", on); box.classList.toggle("on", on);
    });
  });

  /* ---------- factory: the stage rail plays Goal to Merged once, then rests on Merged ---------- */
  var fx = $(".fx");
  if (fx) factory = (function () {
    var radios = $$("input[name=fs]", fx), timer = 0, played = false, user = false, live = false, primed = false;
    function check(i) { radios[i].checked = true; }
    // back to Merged, unless the visitor picked a stage; nothing is primed after this
    function finish() { clearTimeout(timer); if ((live || primed) && !user) check(radios.length - 1); live = false; primed = false; }
    // rewind to Goal only while the factory is still below the fold, like Scene; on screen it rests on Merged
    if (anim && !paused) {
      var fr = fx.getBoundingClientRect();
      if (fr.height && fr.top > window.innerHeight) { primed = true; check(0); }
    }
    function play() {
      if (!anim || paused || user || !primed) return;
      played = true; live = true; primed = false; var i = 0;
      (function next() { timer = setTimeout(function () { i++; check(i); if (i < radios.length - 1) next(); else live = false; }, 2600); })();
    }
    ["pointerdown", "keydown"].forEach(function (ev) { $(".stg", fx).addEventListener(ev, function () { user = true; clearTimeout(timer); live = false; }); });
    if (IO) new IntersectionObserver(function (es) {
      var e = es[0];
      if (seen(e)) { if (!played) play(); } else if (!e.isIntersecting && live) finish();
    }, { threshold: [0, 0.3, 0.6] }).observe(fx);
    return { finish: finish };
  })();

  /* ---------- one-shot reveal ---------- */
  var rvs = $$(".rv");
  if (anim && IO) {
    var ro = new IntersectionObserver(function (es) {
      es.forEach(function (e) { if (e.isIntersecting) { e.target.classList.add("in"); ro.unobserve(e.target); } });
    }, { threshold: 0.12 });
    rvs.forEach(function (r) { ro.observe(r); });
  } else rvs.forEach(function (r) { r.classList.add("in"); });

  /* ---------- a hidden tab stops everything ---------- */
  d.addEventListener("visibilitychange", function () {
    if (d.hidden) {
      scenes.forEach(function (s) { s.finish(); });
      if (factory) factory.finish();
      if (hero) hero.hidden();
      vids.forEach(function (v) { v.pause(); });
    } else {
      if (hero) hero.shown();
      syncVideos();
    }
  });

  h.classList.add("ready");
})();
