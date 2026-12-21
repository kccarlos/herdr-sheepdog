// Opening a web page in the browser: `make test-panel`.
import { test } from "node:test";
import assert from "node:assert/strict";
import { openCommand } from "./setup-link.js";

test("each platform opens the browser its own way", () => {
  const url = "https://example.com/docs";
  assert.deepEqual(openCommand("macos", url), ["open", [url]]);
  assert.deepEqual(openCommand("linux", url), ["xdg-open", [url]]);
  assert.deepEqual(openCommand("windows", url), ["cmd", ["/c", "start", "", url]]);
  assert.deepEqual(openCommand(undefined, url), ["xdg-open", [url]]);
});
