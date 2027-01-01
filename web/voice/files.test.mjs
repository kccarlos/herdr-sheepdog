import test from 'node:test';
import assert from 'node:assert/strict';
import { changeRow, diffHTML, filesPage, sizeOf, viewFor } from './files.js';

const evil = '<img src=x onerror=alert(1)>"';
const at = 'agent/m%3Apay';
const page = (more) => filesPage({ at, root: 'shop', cwd: '/r/shop', ...more });
const goes = (html) => [...html.matchAll(/data-go="([^"]*)"/g)].map((m) => m[1]);

test('nothing a file, its name or git says becomes HTML', () => {
  const file = { path: evil, name: evil, old_path: evil, status: 'renamed', added: evil, deleted: evil, kind: 'file', size: evil, modified: evil };
  const html = [
    page({ part: 'changes', got: { repo: true, branch: evil, hidden: 0, files: [file] } }),
    page({ part: 'changes', got: { repo: true, branch: evil, files: [] } }),
    page({ part: 'changes', path: evil, got: { ...file, root: '/r/shop', diff: '@@ -1 +1 @@ ' + evil + '\n+' + evil } }),
    page({ part: 'files', path: evil + '/' + evil, root: evil, asked: evil, got: { entries: [file, { ...file, kind: 'dir' }, { ...file, blocked: true }] } }),
    page({ part: 'files', asked: evil, got: { entries: [] } }),
    page({ part: 'file', path: evil, got: { ...file, kind: 'text', text: evil } }),
    page({ part: 'file', path: evil, src: evil, got: { ...file, kind: 'image', size: 1 } }),
    page({ part: 'file', path: evil, got: { failed: evil } }),
  ].join('');
  assert.ok(!html.includes('<img src'));
  assert.ok(!/&gt;""/.test(html)); // the quote would end the attribute
});

test('a diff keeps its lines and signs, says where they are, and leaves out what git says about the file', () => {
  const html = diffHTML('diff --git a/x b/x\nindex 1..2\n--- a/x\n+++ b/x\n@@ -40,3 +41,4 @@ startSession\n const a = 1;\n--- old\n+++ new\n+more\n\n@@ -9 +10 @@\n+end\n\\ No newline at end of file\n');
  assert.deepEqual([...html.matchAll(/<span class="(\w*)">(?:<span class="sr">(\w+): <\/span>)?([^<]*)<\/span>/g)].map((m) => m.slice(1)), [
    ['part', undefined, 'Line 41, startSession'], ['', undefined, ' const a = 1;'], ['minus', 'Removed', '--- old'], ['plus', 'Added', '+++ new\n+more'], ['', undefined, ''],
    ['part', undefined, 'Line 10'], ['plus', 'Added', '+end'], ['', undefined, '\\ No newline at end of file']]);
  assert.equal(diffHTML('diff --git a/x b/x\nold mode 100644\nnew mode 100755\n'), '');
});

test('a changed file opens in Files where the agent works, and not when it lies outside or is deleted', () => {
  const open = (cwd, status = 'modified') => goes(page({ part: 'changes', path: 'web/a b.js', cwd, got: { root: '/r/shop', path: 'web/a b.js', status, added: 1, deleted: 0, diff: '@@ -1 +1 @@\n+x' } })).filter((to) => to.includes('/file/'));
  assert.deepEqual(open('/r/shop'), [at + '/file/web/a%20b.js']);
  assert.deepEqual(open('/r/shop/web'), [at + '/file/a%20b.js']);
  assert.deepEqual([open('/r/shop/we'), open('/r/other'), open('/r/shop', 'deleted')], [[], [], []]);
});

test('each folder on the way up can be opened, also with a name that has % or # in it', () => {
  assert.deepEqual(goes(page({ part: 'file', path: '50%/#1/a?.md', got: undefined })), ['/files', '/files/50%25', '/files/50%25/%231'].map((p) => at + p));
  assert.deepEqual(goes(page({ part: 'files', path: 'docs', got: { entries: [{ kind: 'dir', name: 'x', path: 'docs/x' }, { kind: 'link', name: 'y', path: 'docs/y' }, { kind: 'link', name: 'z', path: 'docs/z', blocked: true }] } })), ['/files', '/files/docs/x', '/file/docs/y'].map((p) => at + p));
});

test('what is left out is said', () => {
  const entries = [{ kind: 'file', name: 'a', path: 'a', size: 1 }];
  assert.match(page({ part: 'files', got: { entries, hidden: 1, truncated: true } }), /Not all are shown\. Search.*1 hidden, because it may/);
  assert.match(page({ part: 'changes', got: { repo: true, files: [], hidden: 2 } }), /Nothing has changed since.*2 hidden, because they may/);
  assert.match(page({ part: 'file', path: 'a', got: { kind: 'text', text: 'x', truncated: true } }), /Only the first 1 MB/);
  assert.match(page({ part: 'changes', got: { repo: false, reason: 'not_repo', files: [] } }), /not a git repository/);
  assert.match(page({ part: 'file', path: 'a.png', got: { path: 'a.png', kind: 'image', size: 17 * 1024 * 1024 } }), /too large/);
  assert.match(page({ part: 'changes', path: 'a.png', got: { binary: true, added: 0, deleted: 0, status: 'untracked', diff: '' } }), /not text, or too large/);
  assert.match(page({ part: 'changes', path: 'a', got: { added: 9, deleted: 0, status: 'modified', diff: '@@ -1 +1 @@\n+x', truncated: true } }), /The rest is too long/);
  assert.match(page({ part: 'changes', path: 'a', got: { added: 0, deleted: 0, status: 'untracked', diff: '' } }), /This file is empty/);
});

test('a long file keeps its line numbers over its parts, and its blank lines', () => {
  const html = page({ part: 'file', path: 'a.js', got: { path: 'a.js', kind: 'text', text: Array.from({ length: 401 }, (_, i) => (i === 1 ? '' : 'l' + i)).join('\r\n') + '\r\n' } });
  assert.deepEqual([...html.matchAll(/--n:(\d+);--h:(\d+)/g)].map((m) => m.slice(1).map(Number)), [[0, 200], [200, 200], [400, 1]]);
  assert.match(html, /<span>l0<\/span><span><\/span><span>l2</);
  assert.equal(html.match(/<span>/g).length, 401);
});

test('this branch opens only when nothing else has something, and an empty list says what is true of it', () => {
  const files = [{ path: 'a', status: 'modified' }], none = { repo: true, branch: 'work', files: [] };
  const got = (a, b, more) => ({ repo: true, branch: 'work', base: 'main', files: a, since: { ...none, files: b, ...more } });
  assert.deepEqual([got(files, files), got([], files), got([], [])].map((g) => viewFor(g)), ['', 'branch', '']);
  assert.equal(viewFor(got(files, [{ path: 'b' }]), 'b'), 'branch'); // a diff's address, after a reload
  const said = (g, view = '') => page({ part: 'changes', got: g, view });
  assert.match(said(got([], files)), /is waiting to be committed\. What changed since it left main is under This branch/);
  assert.match(said(got([], [])), /differs from where it left main, and nothing is waiting/);
  assert.match(said(got([], [], { hidden: 1 })), /waiting to be committed\. 1 hidden/);
  assert.match(said(got(files, []), 'branch'), /Nothing on work differs from where it left main\./);
  assert.doesNotMatch(said(none), /This branch/); // no base, or an older computer
});

test('sizes and counts are short, and a count of nothing is left out', () => {
  assert.deepEqual([0, 999, 1000, 999_499, 999_500, 2_340_000].map(sizeOf), ['0 B', '999 B', '1 KB', '999 KB', '1.0 MB', '2.3 MB']);
  assert.doesNotMatch(changeRow({ path: 'a', added: 3, deleted: 0 }, at), /del/);
  assert.doesNotMatch(changeRow({ path: 'a', added: 3, deleted: 1, binary: true }, at), /add/);
});
