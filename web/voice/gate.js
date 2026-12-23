// gate.js: what a browser that may not use the daemon sees in place of the app: how
// to pair it, by the camera in the page or by a pasted link, and on an iPhone or iPad
// that opened a pairing link, the choice between the browser and the app.
import { MSG, appLink, homeText, pairHere, pastedLink } from './pairing.js';
import { offerScan } from './scan.js';

// createGate returns show(title, text, canPair) and choose(pairing); both return false.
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
  $('auth-paste').onsubmit = (e) => {
    e.preventDefault();
    const got = pastedLink($('auth-link').value, daemonId());
    if (got.message) $('auth-text').textContent = got.message;
    else location.hash = got.hash; // as if it was opened: init() listens
  };
  function show(title, text, canPair = false) {
    words = text;
    $('auth-title').textContent = title;
    $('auth-text').textContent = text;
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

  // choose asks where the code of the opened link is used; only what enrolls uses it
  // up. The link stays in the address bar until then, or until the code ran out: iOS
  // may drop this page while the person gets the app, and loads it again after.
  function choose(pairing) {
    const link = location.href, hash = location.hash;
    let ahead = 0, timer = 0; // the computer's clock minus this one's
    const close = () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', tick);
      $('auth-choice').classList.add('hidden');
      history.replaceState(null, '', location.pathname + location.search);
    };
    const tick = () => {
      const min = Math.ceil((pairing.expires * 1000 - Date.now() - ahead) / 60000);
      if (min > 0) $('auth-left').textContent = `This code works for ${min} more minute${min === 1 ? '' : 's'}.`;
      else { close(); show('This code has run out', MSG.over, true); }
    };
    $('auth-app').href = appLink(hash);
    $('auth-browser').onclick = () => { close(); return pairHere(pairing, authDeps(), show, $); };
    $('auth-copy').onclick = () => navigator.clipboard.writeText(link).then(() => MSG.copied, (e) => 'Could not copy: ' + (e.message || e)).then((said) => { $('auth-text').textContent = said; });
    show('Pair with ' + (pairing.name || 'this computer'), MSG.choose);
    $('auth-choice').classList.remove('hidden');
    if (pairing.expires) {
      document.addEventListener('visibilitychange', tick);
      timer = setInterval(tick, 5000);
      const asked = Date.now();
      authDeps().fetch('/api/hello', { cache: 'no-store' }).then((r) => Date.parse(r.headers.get('Date')) - asked || 0, () => 0).then((d) => { ahead = d; if (!$('auth-choice').classList.contains('hidden')) tick(); });
    }
    return false;
  }
  return { show, choose };
}
