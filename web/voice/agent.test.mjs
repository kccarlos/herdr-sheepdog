import { test } from 'node:test';
import assert from 'node:assert/strict';
import { latestHTML, picksHTML, terminalHTML, whereOf } from './agent.js';

const ESC = String.fromCharCode(27);

test('nothing an agent wrote becomes markup, in its words, its files or its terminal', () => {
  const evil = '<img src=x onerror=alert(1)>';
  const a = { current_task: evil, journal: [{ at: evil, last_assistant: evil, error: evil }], last_block: { question: evil, answer: evil } };
  const all = latestHTML(a, { files: [{ path: evil, added: evil, deleted: 1 }] }) + terminalHTML(evil + ESC + '[31m' + evil);
  assert.ok(!all.includes('<img'));
  assert.equal(all.match(/&lt;img/g).length, 8);
});

test("an agent's page has what it said last, and says so when there is nothing", () => {
  assert.match(latestHTML({ last_task: 'Fix it', last_result: { spoken: 'Fixed.' }, journal: [{ last_assistant: 'It is **fixed**.' }] }), /Fix it.*It is <strong>fixed/);
  assert.match(latestHTML({ last_result: { spoken: 'Fixed.' } }), /Its last words.*Fixed\./);
  const long = { journal: [{ last_assistant: 'It is … fixed.' }] };
  assert.match(latestHTML(long, null, '', { text: 'It is, **after all**, fixed.' }), /It is, <strong>after all<\/strong>, fixed/);
  assert.doesNotMatch(latestHTML(long, null, '', { text: 'All.' }), /It is longer/);
  assert.match(latestHTML(long, null, '', { text: 'All.', cut: true }), /It is longer\. <span class="in-term">Its terminal has all of it\./);
  assert.ok(!latestHTML({}, null, '', { text: '<img src=x>' }).includes('<img'));
  assert.match(latestHTML({}), /not said anything yet/);
  assert.equal(whereOf({ kind: 'codex', cwd: '/home/u/shop/' }), 'Codex in shop');
});

test("a terminal's colours are shown and its other codes are not", () => {
  const html = (s) => terminalHTML(s.replaceAll('^', ESC));
  assert.equal(html('^[1;32mok^[0m done'), '<span style="font-weight:700;color:var(--t2)">ok</span> done');
  assert.equal(html('^[38;5;196mred^[39m^[48;2;1;2;3mback^[49m plain'), '<span style="color:rgb(255,0,0)">red</span><span style="background:rgb(1,2,3)">back</span> plain');
  assert.equal(html('^[94mblue^[7mswapped^[27m off'), '<span style="color:var(--t4)">blue</span><span style="color:var(--ink);background:var(--cream)">swapped</span> off');
  assert.equal(html('a^[2Kb^]0;title^\\c^[?25l\r\nd'), 'abc\nd');
  assert.equal(html('─'.repeat(9)), '<span class="rule">' + '─'.repeat(9) + '</span>');
});

// Catches: a menu for a command the computer did not mark (an older computer marks none), or a pick that types something else.
test("the menu's picks are only what the computer marks, and type the command with its word", () => {
  assert.equal(picksHTML([{ name: '/model', args: ['opus'] }, { name: '/compact' }]), '');
  const html = picksHTML([{ name: '/effort', menu: 'Effort', args: ['low', '<img>'] }, { name: '/model', args: ['opus'] }]);
  assert.deepEqual([...html.matchAll(/data-send="([^"]*)"/g)].map((m) => m[1]), ['/effort low', '/effort &lt;img&gt;']);
  assert.ok(!html.includes('<img'));
});
