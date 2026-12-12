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
// herdr-app 0.1.12, the oldest herdr-app it supports: copied from the herdr.d.ts and
// gpui-kit.d.ts that version writes to its home folder. Do not add newer names here.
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

test("the panel imports by name only what herdr-app 0.1.12 exports", () => {
  const missing = [];
  for (const rel of sources("")) {
    const text = readFileSync(join(MOD, rel), "utf8");
    for (const [, names, from] of text.matchAll(/import\s+(?:[\w$]+\s*,\s*)?\{([^}]*)\}\s*from\s*"([^"]+)"/g)) {
      if (from.startsWith(".")) continue;
      const have = OLDEST[from];
      if (!have) {
        missing.push(`${rel}: "${from}" is not a herdr-app 0.1.12 module`);
        continue;
      }
      for (const n of names.split(",").map((s) => s.trim().split(/\s+as\s+/)[0]).filter(Boolean)) {
        if (!have.includes(n)) missing.push(`${rel}: ${n} from "${from}"`);
      }
    }
  }
  assert.deepEqual(missing, [], "read these from `import * as` and check them before use");
});
