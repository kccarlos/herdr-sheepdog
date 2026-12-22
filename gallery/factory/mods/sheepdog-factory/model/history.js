// The conversation the panel knows about: items with server ids, from
// /api/conversation pages, kept sorted by id with each id once. It ports the
// paging half of ConversationHistory (ios/Sources/SheepdogKit); live events
// are not merged here: the store asks the daemon for the newest page, so the
// daemon's own merging rules (internal/web/conversation.go) stay the record.
// Only `upsertItem` takes an item before the page has it (model/fragments.js). Pure: every function returns a new history. No herdr imports.

import { sameValue } from "./equal.js";

// How many items are kept in memory; older pages past this are dropped from
// the top again (the phone's `memoryCapacity`).
export const MEMORY_CAPACITY = 2000;

export const emptyHistory = () => ({ items: [], nextBefore: null, synced: false });

// Each id once (the last copy wins), oldest first.
function normalise(items) {
  const byId = new Map();
  for (const item of items) byId.set(item.id, item);
  return [...byId.values()].sort((a, b) => a.id - b.id);
}

// The newest page (no `before`). The server is the record: every item in the
// range the page covers is replaced by the server's, and a local item in that
// range the server does not have is dropped. Items newer than the page (they
// arrived while it was in flight) are kept, and so are older ones (earlier
// pages) unless the server said it has nothing older. The page's range ends at
// its last item or at `requestedAt` (when the request was sent, in event-id
// microseconds), whichever is later: the server gives a turn the id of its first
// fragment, so a copy made of the turn's later fragments has a newer id. Unlike the phone's, the
// "load older" cursor stays where earlier pages left it when older items are
// kept, so a refresh never sends the panel back over pages it already holds.
export function applyNewest(history, page, requestedAt = 0) {
  const items = page.items ?? [];
  const serverIds = new Set(items.map((i) => i.id));
  const lower = page.next_before == null ? -Infinity : (items[0]?.id ?? -Infinity);
  const upper = Math.max(items[items.length - 1]?.id ?? 0, requestedAt);
  const kept = history.items.filter((i) => !serverIds.has(i.id) && !(i.id >= lower && i.id <= upper));
  const holdsOlder = kept.some((i) => i.id < (items[0]?.id ?? requestedAt));
  const nextBefore = holdsOlder && page.next_before != null ? history.nextBefore : (page.next_before ?? null);
  const next = trimFront({ items: normalise([...kept, ...items]), nextBefore, synced: true });
  return sameHistory(history, next) ? history : next;
}

// The same items and cursor: a refetch that brought nothing new, which must
// not look like a change (every change redraws the list).
function sameHistory(a, b) {
  return a.synced === b.synced && a.nextBefore === b.nextBefore && a.items.length === b.items.length &&
    a.items.every((item, i) => sameValue(item, b.items[i]));
}

// One item shown before the daemon's page has it (model/fragments.js): added,
// or replacing the item with its id. The next newest page replaces it.
export function upsertItem(history, item) {
  const at = history.items.findIndex((i) => i.id === item.id);
  if (at >= 0) {
    if (sameValue(history.items[at], item)) return history;
    return { ...history, items: history.items.map((i, k) => (k === at ? item : i)) };
  }
  return trimFront({ ...history, items: normalise([...history.items, item]) });
}

// How an approval ended, shown before the daemon's page says it (the builder's
// resolve): the approval item of `pendingId` takes `patch`; one that is not
// open any more keeps how it ended when `onlyOpen`. No such item: unchanged.
export function patchApproval(history, pendingId, patch, onlyOpen) {
  if (!pendingId) return history;
  const at = history.items.findIndex((i) => i.kind === "approval" && i.pending_id === pendingId);
  const item = history.items[at];
  if (at < 0 || (onlyOpen && item.resolution !== "open")) return history;
  const next = { ...item, ...patch };
  if (sameValue(item, next)) return history;
  return { ...history, items: history.items.map((i, k) => (k === at ? next : i)) };
}

// An older page (`before` set): merged by id, the server's copy wins.
export function applyOlder(history, page) {
  let items = normalise([...history.items, ...(page.items ?? [])]);
  // Past the memory the oldest go, so what is kept still reaches the newest
  // item (a gap there would be spliced by the next newest page). Paging stops
  // here (`canLoadOlder`), but retain a cursor to say older items exist.
  if (items.length > MEMORY_CAPACITY) {
    items = items.slice(items.length - MEMORY_CAPACITY);
    return { items, nextBefore: items[0].id, synced: true };
  }
  return { items, nextBefore: page.next_before ?? null, synced: true };
}

function trimFront(history) {
  if (history.items.length <= MEMORY_CAPACITY) return history;
  const items = history.items.slice(history.items.length - MEMORY_CAPACITY);
  return { ...history, items, nextBefore: items[0].id };
}

export const newestId = (history) => history.items[history.items.length - 1]?.id ?? 0;
export const canLoadOlder = (history) => history.nextBefore != null && history.items.length < MEMORY_CAPACITY;
export const atMemoryLimit = (history) => history.nextBefore != null && history.items.length >= MEMORY_CAPACITY;
