import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { commentsText, diffLines } from './comments.js';

// The iPhone app's tests read the same cases, so both send the same words.
const { cases } = JSON.parse(readFileSync(new URL('../../ios/Tests/Fixtures/diff-comments.json', import.meta.url), 'utf8'));
for (const c of cases) test('the message: ' + c.name, () => assert.equal(commentsText(c.comments, c.general), c.text));

test('each line of a diff has the number git gives it, a deleted one that of the old side', () => {
  const lines = diffLines('--- a/x\n+++ b/x\n@@ -40,3 +41,4 @@ start\n a\n--- old\n+++ new\n+more\r\n@@ -90 +95 @@\n-end\n\\ No newline at end of file\n+End\n');
  assert.deepEqual(lines.map((l) => [l.deleted ? 'old' : 'new', l.number, l.place, l.text]), [
    ['new', 41, 41, 'a'], ['old', 41, 42, '-- old'], ['new', 42, 42, '++ new'], ['new', 43, 43, 'more'],
    ['old', 90, 95, 'end'], ['new', 95, 95, 'End']]);
});
