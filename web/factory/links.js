// The link to the projects page, where this computer has projects (/api/hello says
// so), with the sign of what is there for you once the page may read the state.
import { showMark } from '../projects/mark.js';

const AGAIN_MS = 30_000, SOON_MS = 5000, LATE_MS = 300_000;
let soon = SOON_MS; // this browser is not signed in yet; longer each time, since the computer logs each refusal
const link = document.getElementById('projects-link');

async function look() {
  let wait = AGAIN_MS;
  if (!document.hidden) {
    const r = await fetch('/api/state', { cache: 'no-store' }).catch(() => null);
    if (r?.ok) {
      soon = SOON_MS;
      showMark(link, (await r.json().catch(() => ({}))).projects);
    } else if (r?.status === 401) [wait, soon] = [soon, Math.min(soon * 2, LATE_MS)];
  }
  setTimeout(look, wait);
}
fetch('/api/hello').then((r) => r.json()).then((h) => {
  link.hidden = !h.features?.includes('projects');
  if (!link.hidden) look();
}, () => {});
