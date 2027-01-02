import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { clock } from './model.js';
import { limit, moment, usageLine, usagePage } from './usage.js';

const HOUR = 3_600_000, now = new Date(2027, 0, 1, 14, 32).getTime(); // a Friday
const at = (hours) => new Date(now + hours * HOUR).toISOString();
const w = (minutes, left, hours, more) => ({ minutes, left, resets_at: at(hours), ...more });
const time = (hours) => clock(now + hours * HOUR);
const day = (hours) => new Date(now + hours * HOUR).toLocaleDateString([], { weekday: 'long' });

// Catches: what is used shown as left, a number after its time, red at 10 per cent, a time that names two moments, "nothing left" with a number, and a limit without a time.
test('what one limit says', () => {
  const says = (...a) => { const l = limit(w(...a), now); return [l.left, Boolean(l.low), l.text]; };
  assert.deepEqual(says(300, 62, 2), [62, false, 'Full again at ' + time(2)]);
  assert.deepEqual(says(300, 62, 12), [62, false, 'Full again at ' + time(12)]); // over midnight
  assert.deepEqual(says(10080, 10, 66), [10, false, `Full again on ${day(66)}, ${time(66)}`]);
  assert.deepEqual(says(10080, 9, 66), [9, true, `Full again on ${day(66)}, ${time(66)}`]);
  assert.deepEqual(says(300, 0, 2), [0, true, 'Nothing left until ' + time(2)]);
  assert.deepEqual(says(300, 100, 2), [100, false, 'Nothing used yet']);
  assert.deepEqual(says(300, 9, 0), [undefined, false, `Full again since ${time(0)}, not read yet.`]);
  assert.deepEqual(says(300, 0, -3), [undefined, false, `Full again since ${time(-3)}, not read yet.`]);
  assert.deepEqual(limit({ minutes: 300, left: 100, group: 'Gemini' }, now), { name: '5 hours, Gemini', left: 100, low: false, text: 'Nothing used yet' });
  assert.equal(limit({ minutes: 10080, left: 50, model: 'Fable' }, now).text, '');
  assert.match(moment(now + 7 * 24 * HOUR, now), /8/);
});

// Catches: a time in the computer's zone instead of the reader's.
test('times are in the zone of who reads', () => {
  const say = (TZ) => execFileSync(process.execPath, ['--input-type=module', '-e', `import { limit } from ${JSON.stringify(new URL('./usage.js', import.meta.url).href)}; console.log(limit({ minutes: 300, left: 5, resets_at: '2027-01-01T16:10:00Z' }, Date.parse('2027-01-01T14:00:00Z')).text)`], { env: { ...process.env, TZ, LC_ALL: 'en_GB.UTF-8' } }).toString().trim();
  assert.notEqual(say('Asia/Tokyo'), say('UTC'));
  assert.match(say('Asia/Tokyo'), /at 0?1:10/);
});

// Catches: other words than the page's, a model's limit for another model, a limit that is over, one of a length without a word, and old numbers without their time.
test('the line on New agent says the same', () => {
  const got = { windows: [w(300, 62, 2), w(10080, 81, 66), w(10080, 40, 66, { model: 'Fable' })] };
  assert.equal(usageLine(got, '', now), `5 hours: 62% left, full again at ${time(2)} · Week: 81% left, full again on ${day(66)}, ${time(66)}`);
  assert.match(usageLine(got, 'claude-fable-5-2', now), / · Week, Fable: 40% left, full again on/);
  assert.equal(usageLine({ windows: [w(300, 62, 0), w(60, 5, 2)] }, '', now), '');
  assert.equal(usageLine({ windows: [w(300, 0, 2), w(10080, 100, 66)] }, '', now), `5 hours: nothing left until ${time(2)} · Week: nothing used yet`);
  const old = (hours) => usageLine({ windows: [w(300, 81, 2, { as_of: at(-hours) })] }, '', now).split(time(2))[1];
  assert.deepEqual([0.9, 1, 3.2].map(old), ['', ' · as of ' + time(-1), ' · as of ' + time(-3.2)]);
  for (const none of [undefined, null, {}, { windows: [] }]) assert.equal(usageLine(none, '', now), '');
});

const KINDS = [{ kind: 'claude', name: 'Claude Code' }, { kind: 'codex', name: 'Codex' }, { kind: 'agy', name: 'Antigravity' }];
const page = (plans, more) => usagePage({ kinds: KINDS, plans, host: 'Work Mac', now, ...more });
/** The words of each program's block. */
const blocks = (html) => html.split('<div class="limits-top">').slice(1).map((b) => b.split('</ul>')[0].replace(/<[^>]*>/g, '|').replace(/\|+/g, '|'));

// Catches: one program's failure that hides another's numbers, "install CodexBar" for a failure, and a state without its words.
test('each program has its own state', () => {
  const [claude, codex, agy] = blocks(page({ claude: { windows: [w(300, 62, 2)], at: now }, codex: { windows: [], at: now }, agy: { failed: true } }));
  assert.equal(claude, `|Claude Code|5 hours|62% left|Full again at ${time(2)}|`);
  assert.equal(codex, '|Codex|Codex does not say what is left.|');
  assert.equal(agy, '|Antigravity|Could not read this.|Try again|');
  assert.match(blocks(page({ agy: { windows: [], at: now } }))[2], /Not known\. To see it here, install CodexBar on Work Mac\./);
  assert.match(blocks(page({}))[0], /Reading…/);
  assert.match(page({}, { kinds: [] }), /were not found on Work Mac/);
  assert.match(page({}, { kinds: { failed: true } }), /data-usage="all"/);
  assert.match(page({}), /Your own plans’ limits\. Sheepdog only reads them\./);
});

// Catches: old numbers gone while new ones are read, or shown as new, a bar after the limit's time, and no way on without a connection.
test('old numbers stay and say how old they are', () => {
  const was = { windows: [w(300, 62, 2), w(10080, 9, -1)], at: now - 3.2 * HOUR };
  for (const html of [page({ claude: { ...was, reading: true } }), page({ claude: { ...was, failed: true } }), page({ claude: was }, { offline: true })]) {
    const [claude] = blocks(html);
    assert.equal(claude, `|Claude Code|As of ${time(-3.2)}|5 hours|62% left|Full again at ${time(2)}|Week|Full again since ${time(-1)}, not read yet.|`);
    assert.equal(html.split('class="bar').length, 2);
  }
  const off = page({ claude: was }, { offline: true });
  assert.match(off, /Offline.*Try now/s);
  assert.match(blocks(off)[1], /Loads when Work Mac is connected\./);
  assert.match(page({}, { offline: true, kinds: null }), /Loads when Work Mac is connected\./);
});

test('nothing the computer wrote becomes HTML', () => {
  const evil = '<img src=x onerror=alert(1)>"';
  const html = page({ [evil]: { windows: [w(300, 5, 2, { group: evil, model: evil })], at: now } }, { kinds: [{ kind: evil, name: evil }, { kind: 'x', name: evil }], host: evil });
  assert.ok(!html.includes('<img'));
});
