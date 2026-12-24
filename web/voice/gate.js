// gate.js: what a browser that may not use the daemon sees in place of the app: how
// to pair it, by the camera in the page or by a pasted link, and on an iPhone or iPad
// that opened a pairing link, the choice between the browser and the app.
import { MSG, appLink, homeText, pairHere, pastedLink } from './pairing.js';
import { offerScan } from './scan.js';

// The link of an open choice is kept for this tab, not in the address, which a Home
// Screen icon would keep for ever: iOS may drop the page while the person gets the app,
// and loads it again after. A code works for 10 minutes.
const KEPT = 'pairing-link', LIFE_MS = 600_000;
const store = (f) => { try { return f(sessionStorage); } catch (_) { return null; } };
export const keptLink = () => store((s) => { const [hash, at] = JSON.parse(s.getItem(KEPT)); return Date.now() - at < LIFE_MS ? hash : ''; }) || '';

// createGate returns show(title, text, canPair) and choose(pairing, hash); both return false.
export function createGate({ $, daemonId, authDeps }) {
  let scans = null, words = ''; // scans: null before the first look
  const paste = () => {
    $('auth-other').hidden = true;
    $('auth-paste').hidden = false;
    // An app on the iOS Home Screen has its own storage, and the phone's camera opens Safari.
    if (navigator.standalone) $('auth-text').textContent = homeText(words);
  };
  const without = () => { scans = false; if (!$('auth-scan').hidden) paste(); };
  const paired = async (pairing) => {
    await pairHere(pairing, authDeps(), show, $);
    if (!$('auth-start').classList.contains('hidden')) $('auth-start').focus();
  };
  $('auth-other').addEventListener('click', () => { paste(); $('auth-link').focus(); });
  $('auth-reload').addEventListener('click', () => location.reload());
  $('auth-paste').onsubmit = (e) => {
    e.preventDefault();
    const got = pastedLink($('auth-link').value, daemonId());
    if (got.message) $('auth-text').textContent = got.message;
    else location.hash = got.hash; // as if it was opened: init() listens
  };
  function show(...said) { // anything but the choice ends it
    store((s) => s.removeItem(KEPT));
    $('auth-choice').classList.add('hidden');
    return draw(...said);
  }
  function draw(title, text, canPair = false) {
    words = text;
    $('auth-title').textContent = title;
    $('auth-text').textContent = text;
    $('auth-reload').hidden = !text.startsWith(MSG.store);
    $('auth-scan').hidden = !canPair;
    $('auth-other').hidden = !canPair;
    $('auth-paste').hidden = true;
    if (canPair) {
      if (scans === null) scans = offerScan($('auth-scan'), { paired, without });
      if (!scans) paste();
    }
    $('auth-gate').classList.remove('hidden');
    $('app-main').classList.add('hidden');
    return false;
  }

  // choose asks where the code of the opened link (hash) is used; only what enrolls uses it up.
  function choose(pairing, hash) {
    if (keptLink() !== hash) store((s) => s.setItem(KEPT, JSON.stringify([hash, Date.now()])));
    $('auth-app').href = appLink(hash);
    $('auth-browser').onclick = () => pairHere(pairing, authDeps(), show, $);
    $('auth-copy').onclick = () => navigator.clipboard.writeText(location.origin + location.pathname + hash).then(() => MSG.copied, (e) => 'Could not copy: ' + (e.message || e)).then((said) => { $('auth-text').textContent = said; });
    draw('Pair with ' + (pairing.name || 'this computer'), MSG.choose);
    $('auth-choice').classList.remove('hidden');
    return false;
  }
  return { show, choose };
}
