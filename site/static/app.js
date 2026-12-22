/* sheepdog site. No dependencies. Every page works without this file: it adds the Copy buttons,
   "Send to my computer" and the film in a dialog. Nothing plays by itself. */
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
})();
