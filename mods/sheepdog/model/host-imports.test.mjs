// One missing import stops the whole mod: herdr-app refuses to load it ("Could not
// find export 'ScrollHandle' in module 'gpui-base'", #911). So every name the panel
// imports from herdr-app's modules must exist in the oldest herdr-app it supports;
// anything newer is read from `import * as` and checked before use (ui/graph.js).

import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const MOD = new URL("..", import.meta.url).pathname;

// The value exports (const, function, class) of each module the panel imports from, in
// herdr-app 0.1.12, the oldest herdr-app it supports. Change this list only when that
// oldest version changes, never to let a newer name in. To refresh it, start the oldest
// supported herdr-app once and read the two files it writes to its home folder
// (~/.config/herdr-app, or $HERDR_APP_HOME):
//   herdr.d.ts      the "herdr" module: its top-level export lines.
//   gpui-kit.d.ts   the blocks `declare module "gpui-kit" {`, "gpui-base", "fs/promises"
//                   and "net": the export lines inside each block.
// Keep only the names of `export const`, `export function`, `export class` (also
// `abstract class`), not interface or type:
//   grep -oE '^ *export (declare )?(abstract )?(const|function|class) [A-Za-z_$][A-Za-z0-9_$]*' herdr.d.ts
// and the same on gpui-kit.d.ts, one module block at a time.
const OLDEST = {
  "gpui-kit": ["Background", "PathBuilder", "View", "div", "image", "list", "svg", "uniform_list"],
  "gpui-base": ["Accordion", "AccordionHeader", "AccordionItem", "AccordionPanel", "AccordionTrigger", "Avatar", "AvatarFallback", "AvatarImage", "Button", "CalendarState", "Checkbox", "Collapsible", "Combobox", "DatePicker", "DockArea", "Editor", "EditorState", "HoverCard", "Input", "InputState", "Link", "NumberInput", "OtpInput", "OtpState", "Pagination", "Popover", "Popup", "Progress", "ProgressIndicator", "ProgressTrack", "Radio", "RadioGroup", "Scrollbar", "Select", "Slider", "SliderIndicator", "SliderState", "SliderThumb", "SliderTrack", "Switch", "Tab", "Table", "TableBody", "TableCaption", "TableCell", "TableHead", "TableHeader", "TableRow", "Tabs", "TextView", "Textarea", "TextareaState", "Toggle", "ToggleGroup", "VirtualListScrollHandle", "dock_area", "dock_content", "h_flex", "h_resizable", "h_virtual_list", "pagination_items", "resizable_panel", "set_theme", "v_flex", "v_resizable", "v_virtual_list"],
  "fs/promises": ["exists", "mkdir", "readFile", "readdir", "rmdir", "unlink", "writeFile"],
  "net": ["connect"],
  "herdr": ["agents", "appHome", "closeOverlay", "commands", "exec", "feedbackAttachImages", "feedbackClearImages", "feedbackPasteImage", "feedbackPickImages", "feedbackPreview", "focused", "fonts", "hc", "home", "keys", "knownAgents", "layout", "layouts", "machines", "nextCommand", "notify", "openOverlay", "panes", "pickFolder", "placement", "playSound", "presentUpdateNotes", "props", "readTextFile", "run", "sendFeedback", "setAgentOrder", "setShared", "settings", "shared", "spaces", "telemetry", "terminals", "theme", "themes", "updates", "watchFolder", "window", "writeTextFile"],
};

function sources(dir) {
  return readdirSync(join(MOD, dir), { withFileTypes: true }).flatMap((e) => {
    const rel = dir ? `${dir}/${e.name}` : e.name;
    if (e.isDirectory()) return sources(rel);
    return e.name.endsWith(".js") ? [rel] : [];
  });
}

const host = (from) => !from.startsWith(".");
const named = (list) => list.split(",").map((s) => s.trim().split(/\s+as\s+/)[0].trim()).filter(Boolean);

// What in one file would stop the mod on the oldest herdr-app: a name it lacks, a
// module it lacks, a default import (no host module has one), or a dynamic import
// (use `import * as` at the top and check the name before use).
function problems(rel, text) {
  const out = [];
  const statement = /\b(import|export)\s+([^;'"`]*?)\s*\bfrom\s*(['"])([^'"]+)\3/g;
  for (const [, kind, clause, , from] of text.matchAll(statement)) {
    if (!host(from)) continue;
    const have = OLDEST[from];
    if (!have) {
      out.push(`${rel}: "${from}" is not a herdr-app 0.1.12 module`);
      continue;
    }
    const braces = clause.match(/\{([^}]*)\}/);
    const rest = clause.replace(/\{[^}]*\}/, "").replace(/\*\s*(as\s+[\w$]+)?/, "").replace(/,/g, "").trim();
    if (kind === "import" && rest) out.push(`${rel}: default import ${rest} from "${from}"`);
    for (const n of braces ? named(braces[1]) : []) if (!have.includes(n)) out.push(`${rel}: ${n} from "${from}"`);
  }
  for (const [, , from] of text.matchAll(/\bimport\s*\(\s*(['"`])([^'"`]+)\1/g)) {
    if (host(from)) out.push(`${rel}: dynamic import of "${from}"`);
  }
  return out;
}

test("the panel imports by name only what herdr-app 0.1.12 exports", () => {
  const found = sources("").flatMap((rel) => problems(rel, readFileSync(join(MOD, rel), "utf8")));
  assert.deepEqual(found, [], "read these from `import * as` and check them before use");
});

// Each form a mod can reach a host module by is caught, and the allowed ones are not.
test("every import form is checked", () => {
  const bad = {
    'import { ScrollHandle } from "gpui-base";': ['x.js: ScrollHandle from "gpui-base"'],
    "import { ScrollHandle } from 'gpui-base';": ['x.js: ScrollHandle from "gpui-base"'],
    'import {\n  h_flex,\n  ScrollHandle as S,\n} from "gpui-base";': ['x.js: ScrollHandle from "gpui-base"'],
    'export { ScrollHandle } from "gpui-base";': ['x.js: ScrollHandle from "gpui-base"'],
    'import herdr from "herdr";': ['x.js: default import herdr from "herdr"'],
    'import kit, { div } from "gpui-kit";': ['x.js: default import kit from "gpui-kit"'],
    'const b = await import("gpui-base");': ['x.js: dynamic import of "gpui-base"'],
    'import { readFile } from "node:fs";': ['x.js: "node:fs" is not a herdr-app 0.1.12 module'],
  };
  for (const [src, want] of Object.entries(bad)) assert.deepEqual(problems("x.js", src), want, src);
  const fine = ['import * as base from "gpui-base";', 'import { h_flex, v_flex as col } from "gpui-base";', "import { exists } from 'fs/promises';", 'import { scene } from "./ui/graph.js";', 'const m = await import("./model/graph.js");', 'export * as kit from "gpui-kit";'];
  for (const src of fine) assert.deepEqual(problems("x.js", src), [], src);
});
