// Plays the site's demos. The markup without this file is each demo's finished frame, which is
// what no JS and reduced motion show. html.anim (set in <head> only without reduced motion)
// gates the motion; this file adds html.ready, and the CSS then holds each animation at its
// start until its stage is 30% in view. Pause motion stops every demo for the visit.
(() => {
  const root = document.documentElement;

  // Copy prompt: shown only with JS (no JS: the prompt is plain text to select).
  const status = document.querySelector('[data-copied]');
  document.querySelectorAll('[data-copy]').forEach(b => {
    b.hidden = false;
    const label = b.textContent;
    const say = text => {
      b.textContent = status.textContent = text;
      setTimeout(() => { b.textContent = label; status.textContent = ''; }, 2500);
    };
    b.addEventListener('click', () => Promise.resolve()
      .then(() => navigator.clipboard.writeText(document.getElementById(b.dataset.copy).textContent))
      .then(() => say(b.dataset.done), () => say(b.dataset.fail)));
  });
  // The install tabs start on Linux desktop for a Linux browser; SSH is never guessed.
  const linux = document.getElementById('os-linux');
  if (linux && /Linux/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent)) linux.checked = true;

  if (!root.classList.contains('anim')) return;
  const KEY = 'sd-motion-paused';
  // sessionStorage can throw (storage disabled, some private modes): then the choice lasts this page only.
  const load = () => { try { return sessionStorage.getItem(KEY) === '1'; } catch { return false; } };
  const save = on => { try { sessionStorage.setItem(KEY, on ? '1' : '0'); } catch { /* not remembered */ } };
  let paused = load();

  // A sentence fades in word by word (character by character where there are no spaces).
  document.querySelectorAll('[data-words]').forEach(el => {
    const text = el.textContent;
    const parts = /\s/.test(text) ? text.split(/(\s+)/) : [...text];
    el.textContent = '';
    let i = 0;
    parts.forEach(part => {
      if (!part.trim()) return el.append(part);
      const span = document.createElement('span');
      span.className = 'w';
      span.style.setProperty('--i', i++);
      span.textContent = part;
      el.append(span);
    });
  });
  root.classList.add('ready');

  const stages = [...document.querySelectorAll('[data-stage]')];
  const anims = el => el.getAnimations({ subtree: true });
  const inView = new Map();
  // A finished animation stays finished: play() would rewind it, and the hero plays once.
  const show = el => anims(el).forEach(a => {
    if (paused) a.finish();
    else if (a.playState !== 'finished') inView.get(el) ? a.play() : a.pause();
  });
  const watch = new IntersectionObserver(entries => entries.forEach(e => {
    inView.set(e.target, e.isIntersecting);
    show(e.target);
  }), { threshold: 0.3 });
  stages.forEach(el => watch.observe(el));

  // Cards reveal once, staggered, when a fifth of their row is in view.
  const reveal = new IntersectionObserver(entries => entries.forEach(e => {
    if (e.isIntersecting) { e.target.classList.add('in'); reveal.unobserve(e.target); }
  }), { threshold: 0.2 });
  document.querySelectorAll('.rv').forEach(el => reveal.observe(el));

  const buttons = [...document.querySelectorAll('[data-pause]')];
  function setPaused(on) {
    paused = on;
    save(on);
    root.classList.toggle('paused', on);
    buttons.forEach(b => {
      b.classList.toggle('is-paused', on);
      b.setAttribute('aria-pressed', on);
      b.lastChild.textContent = on ? b.dataset.play : b.dataset.pause;
    });
    stages.forEach(show);
  }
  buttons.forEach(b => b.addEventListener('click', () => setPaused(!paused)));
  document.querySelectorAll('[data-replay]').forEach(b => b.addEventListener('click', () => {
    if (paused) setPaused(false);
    const stage = document.getElementById(b.dataset.replay);
    anims(stage).forEach(a => { a.currentTime = 0; });
    show(stage);
  }));
  // A newly shown sample chat plays in view, like any stage.
  document.addEventListener('change', e => { if (e.target.name === 'os') stages.forEach(show); });
  setPaused(paused);
  matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change', () => location.reload());
})();
