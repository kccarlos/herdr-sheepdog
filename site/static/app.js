/* sheepdog site. No dependencies. Every page works without this file: it adds the Copy buttons,
   "Send to my computer", the film in a dialog, and the front page's short motion. That motion is
   silent, ends by itself, and is left out for people who ask for less motion: they see its last picture. */
(function () {
  "use strict";
  var d = document;
  function $(s, r) { return (r || d).querySelector(s); }
  function $$(s, r) { return Array.prototype.slice.call((r || d).querySelectorAll(s)); }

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
    var label = $("span", b), name = label.textContent, timer;
    b.hidden = false;
    b.addEventListener("click", function () {
      var el = d.getElementById(b.getAttribute("data-copy"));
      if (!el) return;
      var text = el.innerText.trim();
      function done(ok) {
        if (!ok) selectText(el);
        label.textContent = status.getAttribute(ok ? "data-ok" : "data-fail");
        clearTimeout(timer);
        timer = setTimeout(function () { label.textContent = name; }, 2000);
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

  /* ---------- send this page to the computer: the share sheet, else copy the link ---------- */
  var send = $("[data-send]");
  if (send) {
    var sb = $("button", send), url = location.href.split("#")[0];
    send.hidden = false;
    sb.addEventListener("click", function () {
      if (navigator.share) { navigator.share({ title: d.title, url: url }).catch(function () {}); return; }
      if (!navigator.clipboard) { say(false); return; }
      navigator.clipboard.writeText(url).then(function () { sb.textContent = sb.getAttribute("data-sent"); say(true); }, function () { say(false); });
    });
  }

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

  /* ---------- the front page's motion ---------- */
  if (matchMedia("(prefers-reduced-motion:reduce)").matches || !("IntersectionObserver" in window)) return;
  /* go runs once, when that part of el is in view, or el fills that part of a low window. */
  function seen(el, part, go) {
    if (el) new IntersectionObserver(function (es, o) {
      var e = es[es.length - 1];
      if (e.intersectionRatio >= part || e.intersectionRect.height >= part * innerHeight) { o.disconnect(); go(); }
    }, { threshold: [.1, .2, .3, .4, .5, .6] }).observe(el);
  }

  /* One Pause button for what moves by itself on the first screen: the phone clip, and the dog for as long as it is there. */
  var pz = $(".pz"), clip = null, dog = null, held = false;
  function button() {
    var on = dog ? !held : !!clip && !clip.paused;
    pz.setAttribute("aria-label", pz.getAttribute(on ? "data-pause" : "data-play"));
    $("use", pz).setAttribute("href", on ? "#i-pause" : "#i-play");
    pz.hidden = !dog && (!clip || clip.ended) && d.activeElement !== pz;  // never hide it under the keyboard focus
  }
  if (pz) {
    pz.addEventListener("blur", function () { setTimeout(button); });
    pz.addEventListener("click", function () {
      held = dog ? !held : !!clip && !clip.paused;
      if (held) { if (clip) clip.pause(); }
      else if (clip && (!dog || !clip.ended)) clip.play().catch(function () {});
      if (dog) dog.hold(held);
      button();
    });
  }

  /* The phone clip, twice; the bubbles light up in step. Not loaded on narrow screens, where the phone is hidden. */
  var trip = $("[data-trip]"), still = $("[data-clip]");
  if (trip && matchMedia("(min-width:641px)").matches) {
    var v = d.createElement("video"), bubbles = $$("[data-at]", trip), at = 0;
    var light = function () { bubbles.forEach(function (b) { b.classList.toggle("on", v.ended || v.currentTime >= +b.getAttribute("data-at")); }); };
    v.muted = v.playsInline = true;
    v.setAttribute("aria-hidden", "true");
    v.poster = still.currentSrc;
    v.src = still.getAttribute("data-clip");
    still.after(v);
    v.loop = true;  // until the second run has begun
    v.addEventListener("timeupdate", function () { if (v.currentTime < at) v.loop = false; at = v.currentTime; light(); });
    v.addEventListener("ended", button);
    v.addEventListener("play", function () { clip = v; light(); trip.classList.add("play"); button(); });
    v.addEventListener("pause", function () { trip.classList.remove("play"); button(); });  // also when the browser pauses it
    v.play().catch(function () {});
  }

  /* The dog peeks in, rounds up the agents, and lets you lead it (herd.js). Fetched when the page is done; if it
     cannot run here, or data is to be saved, the first screen stays as it is. */
  var hero = $("[data-herd]");
  if (hero && window.WebAssembly && !(navigator.connection && navigator.connection.saveData)) {
    var gone = function () { dog = null; button(); };
    var come = function () {
      import(new URL(hero.getAttribute("data-herd"), d.baseURI)).then(function (m) { return m.start(hero, gone); })
        .then(function (it) { dog = it; dog.hold(held); button(); }).catch(function () {});
    };
    if (d.readyState === "complete") come(); else addEventListener("load", come);
  }

  /* Once each, when it comes into view: the agent that waits rises, the dots run, the tasks turn green. */
  var list = $("[data-bd]"), graph = $("[data-gr]");
  if (list) list.classList.add("t0");
  seen(list, .6, function () { setTimeout(function () { list.classList.add("mv"); list.classList.remove("t0"); }, 900); });
  $$("[data-go]").forEach(function (el) { seen(el, .3, function () { el.classList.add("go"); }); });
  $$("[data-in]").forEach(function (el) { el.classList.add("pm-wait"); seen(el, .3, function () { el.classList.remove("pm-wait"); }); });
  $$(".pm").forEach(function (el) {
    var pause = $(".pm-pz", el), box = $("input", pause), done = false;
    var over = function () { if (done && d.activeElement !== box) pause.hidden = true; };  // never hide it under the keyboard focus
    el.classList.add("pm-wait");
    box.addEventListener("blur", function () { setTimeout(over); });
    seen(el, .3, function () {
      el.classList.remove("pm-wait");
      pause.hidden = false;
      Promise.allSettled(el.getAnimations({ subtree: true }).map(function (a) { return a.finished; })).then(function () { done = true; over(); });
    });
  });
  if (graph) graph.classList.add("g-1");
  seen(graph, .6, function () {
    [2, 3, 4].forEach(function (n) { setTimeout(function () { graph.setAttribute("class", "gr mv g-" + n); }, n * 1100 - 1000); });
  });
})();
