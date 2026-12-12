// How the panel opens a web page (the agents' install pages, the docs) in the
// user's browser. No herdr imports: the caller runs it with `exec`.

// The program that opens a URL in the default browser, per herdr's
// `window().platform` ("macos", "linux", "windows"); anything else is Linux.
export function openCommand(platform, url) {
  if (platform === "macos") return ["open", [url]];
  if (platform === "windows") return ["cmd", ["/c", "start", "", url]];
  return ["xdg-open", [url]];
}
