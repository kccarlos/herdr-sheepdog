// scan.js: reads the pairing code with the camera, inside the page, for a browser
// that is not paired (/voice and /factory). Pictures stay in this page: each one is
// looked at and written over by the next. The scanned link is never opened; its code
// goes to the caller, which pairs with it as with a pasted link.
import { onThisComputer, parsePairing, pastedLink } from './pairing.js';

const LOOK_EVERY_MS = 120;
const CAMERA = { audio: false, video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } } };

export const SAY = {
  wait: 'Starting the camera. Allow it if the browser asks.',
  on: 'The camera is on. Point it at the code.',
  where: 'The code is on your computer: in the Phone row of its setup page, or run sheepdog pair.',
  foreign: 'This is not a Sheepdog code.',
  silent: 'Your computer does not answer. Is it awake, and on the same network?',
  https: 'The camera works only on an https address. Open the address from the pairing code.',
};
const BUSY = 'Another app is using the camera. Close it, then try again.';
const TROUBLE = {
  NotAllowedError: 'The browser blocks the camera. Press the button again and allow it. If it does not ask, allow the camera for this page in the browser\'s settings.',
  NotFoundError: 'The browser found no camera on this device.',
  NotReadableError: BUSY,
  AbortError: BUSY,
};
const FAILED = 'The camera did not start. Try again.';
const NO_READER = 'This page could not load what reads the code. Check the connection, load the page again and try once more.';

// readCode is what a scanned text means for the computer this page is from (here:
// {id, name}): {pairing}, or {say} to keep looking.
export function readCode(text, here) {
  const { hash } = pastedLink(text);
  if (!hash) return { say: SAY.foreign };
  if (!here?.id) return { say: SAY.silent };
  const p = parsePairing(hash);
  if (p.daemonId === here.id) return { pairing: p };
  return { say: `This code is for ${p.name || 'another computer'}. Show the code on ${here.name || 'the computer this page is from'}.` };
}

// decoder reads a canvas: with the browser's own BarcodeDetector, or, where there is
// none (Safari, Firefox) or it does not work, with /static/qr.
export async function decoder(Native = globalThis.BarcodeDetector, load = () => import('/static/qr/decode.js')) {
  const make = (D) => new D({ formats: ['qr_code'] });
  const vendored = async () => make((await load()).BarcodeDetector);
  const reads = Native && (await Native.getSupportedFormats().catch(() => [])).includes('qr_code');
  let own = !reads, d = reads ? make(Native) : await vendored();
  return async (picture) => {
    let found;
    try {
      found = await d.detect(picture);
    } catch (e) {
      if (own) throw e;
      own = true;
      d = await vendored();
      found = await d.detect(picture);
    }
    return found[0]?.rawValue || '';
  };
}

// scan runs the camera until it read this computer's code ({pairing}), could not
// ({error}) or was stopped (null). The camera is off when it returns, and at once when
// signal aborts. look(video) is the text of a code in sight, hello() the computer.
export async function scan({ media, video, look, hello, say, signal, pause = LOOK_EVERY_MS }) {
  let stream = null, lost = false;
  const stop = () => { stream?.getTracks().forEach((t) => t.stop()); video.srcObject = null; };
  const ask = () => hello().catch(() => null);
  signal.addEventListener('abort', stop);
  try {
    say(SAY.wait);
    let here = ask();
    stream = await media.getUserMedia(CAMERA);
    if (signal.aborted) return null;
    for (const t of stream.getTracks()) t.addEventListener('ended', () => { lost = true; });
    video.srcObject = stream;
    await video.play();
    say(SAY.on);
    while (!signal.aborted) {
      if (lost) return { error: BUSY };
      const text = await look(video).catch(() => null);
      if (text === null) return signal.aborted ? null : { error: NO_READER };
      if (text && !signal.aborted) {
        let got = readCode(text);
        if (got.say === SAY.silent) {
          if (!(await here)?.id) here = ask();
          got = readCode(text, await here);
        }
        if (signal.aborted) return null;
        if (got.pairing) return got;
        say(got.say);
      }
      await new Promise((r) => { setTimeout(r, pause); });
    }
    return null;
  } catch (e) {
    return signal.aborted ? null : { error: TROUBLE[e?.name] || FAILED };
  } finally {
    signal.removeEventListener('abort', stop);
    stop();
  }
}

// openScanner shows the camera in a dialog and returns what scan does.
async function openScanner() {
  const box = document.createElement('dialog'), stopped = new AbortController();
  box.className = 'scan';
  box.setAttribute('aria-labelledby', 'scan-title');
  box.innerHTML = `<h2 id="scan-title" tabindex="-1" autofocus>Scan the code</h2><div class="scan-view"><video playsinline muted aria-hidden="true"></video></div>`
    + `<p id="scan-say" role="status"></p><p class="muted">${SAY.where}</p><button type="button" id="scan-cancel">Cancel</button>`;
  document.body.append(box);
  const cancel = () => { stopped.abort(); box.close(); };
  const away = () => { if (document.hidden) cancel(); };
  box.addEventListener('cancel', cancel); // Esc, or Back on Android
  box.querySelector('#scan-cancel').addEventListener('click', cancel);
  document.addEventListener('visibilitychange', away);
  box.showModal();
  const canvas = document.createElement('canvas'), pen = canvas.getContext('2d', { willReadFrequently: true });
  const read = decoder();
  read.catch(() => {}); // look() below meets it
  const line = box.querySelector('#scan-say');
  try {
    return await scan({
      media: navigator.mediaDevices, video: box.querySelector('video'), signal: stopped.signal,
      say: (text) => { if (line.textContent !== text) line.textContent = text; },
      hello: () => fetch('/api/hello', { cache: 'no-store', signal: AbortSignal.timeout?.(8000) }).then((r) => r.json()).then((h) => h.computer),
      look: async (video) => { // the square the page shows
        const w = video.videoWidth, h = video.videoHeight, side = Math.min(w, h);
        if (!side) return '';
        if (canvas.width !== side) canvas.width = canvas.height = side;
        pen.drawImage(video, (w - side) / 2, (h - side) / 2, side, side, 0, 0, side, side);
        return (await read)(canvas);
      },
    });
  } finally {
    canvas.width = canvas.height = 0;
    document.removeEventListener('visibilitychange', away);
    box.close();
    box.remove();
  }
}

// offerScan puts the button "Scan the code" in host. paired(pairing) gets the code;
// without() is told when there is no scan here, so that another way can show. Returns
// whether the button is there, as far as the browser tells before it asks.
export function offerScan(host, { paired, without = () => {}, open = openScanner }) {
  const button = document.createElement('button'), trouble = document.createElement('p');
  button.setAttribute('type', 'button');
  button.className = 'scan-btn';
  button.textContent = 'Scan the code';
  trouble.className = 'scan-trouble';
  trouble.setAttribute('role', 'alert');
  host.append(button, trouble);
  const no = (why) => { button.hidden = true; trouble.textContent = why; without(); return false; };
  button.addEventListener('click', async () => {
    trouble.textContent = '';
    const got = await open();
    if (got?.error) { trouble.textContent = got.error; without(); }
    if (got?.pairing) await paired(got.pairing);
    if (!host.hidden) button.focus();
  });
  button.hidden = false;
  if (onThisComputer(location.href)) return no('');
  if (!globalThis.isSecureContext) return no(SAY.https);
  const media = globalThis.navigator?.mediaDevices;
  if (!media?.getUserMedia) return no('');
  // The kinds of devices are told without a permission; an empty list tells nothing.
  media.enumerateDevices?.().then((all) => { if (all.length && !all.some((d) => d.kind === 'videoinput')) no(''); }, () => {});
  return true;
}
