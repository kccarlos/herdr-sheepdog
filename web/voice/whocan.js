// What this browser may do, as the daemon says, so the page shows no link or
// button that is refused.

// /debug answers this computer only (a paired phone gets 403).
export async function showDebugLink(fetch, link) {
  const res = await fetch('/debug', { method: 'HEAD', cache: 'no-store' }).catch(() => null);
  link.hidden = !res?.ok;
}

// This computer's own unpaired browser cannot tap a factory question: the
// daemon takes a paired device's tap or a spoken answer (dev/reference/factory).
export async function isUnpaired(fetch) {
  const res = await fetch('/api/devices/self', { cache: 'no-store' }).catch(() => null);
  const self = res?.ok ? await res.json().catch(() => null) : null;
  return self?.kind === 'local';
}
