// The notice that the panel on this computer is older than the daemon's. The
// daemon replaces an unchanged panel by itself after an upgrade (herdr-app
// reloads it), so this shows only when it must not or may not: the panel was
// changed, was not installed by `sheepdog setup`, or panel.auto_update is
// off. `panel` is /api/state's `panel` (dev/reference/ws-contract.md). Pure; no
// herdr imports.

export const PANEL_UPDATE_COMMAND = "sheepdog setup";

// herdr-app's window changed but the Sheepdog layout was edited, so the
// daemon did not build it again ("newer"), or that window has no row for the
// panel ("no_place"): /api/state's panel.layout. Said once per window
// (`seen` is the layout_base last dismissed); Use it keeps the edited file.
export function layoutNotice(panel, seen) {
  if (!panel?.layout || !panel.layout_base || panel.layout_base === seen) return null;
  if (panel.layout === "newer") {
    return {
      title: "herdr-app has a newer window",
      text: "Your Sheepdog layout was changed, so it was not built again. Use it keeps yours as a backup.",
      action: "Use it", args: ["--layout"], seen: panel.layout_base,
    };
  }
  if (panel.layout !== "no_place") return null;
  return {
    title: "No place for the panel",
    text: "herdr-app's new window has no row for Sheepdog, so your layout stays as it was. Open Sheepdog from herdr-app's command palette as a window.",
    seen: panel.layout_base,
  };
}

// { title, text, command } or null.
export function panelUpdateNotice(panel) {
  if (!panel || !panel.installed || !panel.update_available) return null;
  if (!panel.modified && panel.auto_update !== false) return null;
  const why = panel.modified
    ? "This panel was changed on this computer or not installed by sheepdog, so it is left as it is."
    : "Updating the panel by itself is turned off (panel.auto_update).";
  return {
    title: "A newer panel is available",
    text: `${why} Run ${PANEL_UPDATE_COMMAND} to update it.`,
    command: PANEL_UPDATE_COMMAND,
  };
}

// The panel's notices show once Sheepdog answers, also before a voice key
// (phase "setup"), when a first-time user sees Welcome.
export function showsNotice(phase) {
  return phase === "ok" || phase === "setup";
}
