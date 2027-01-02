# Updates: the check, `sheepdog update` and the restart after an upgrade

Reference · Current · Code claims checked 2026-12-23; panel layout rules only spot-checked, brew and herdr behaviour not re-tried

Code: `internal/update` (the check, the cache, the installer, the watcher), `cmd/sheepdog/update.go`
(`sheepdog update`), `cmd/sheepdog/updater.go`
(wiring, `POST /api/update`, CLI notices, the restart), `cmd/sheepdog/serve.go` (the restart branch of the serve
loop), `web/static/update-banner.js` (the pages), `ios/Sources/SheepdogKit/MacUpdater.swift` (the
Mac menu). The user's view is
[install.md](../../docs/install.md#update); the keys are `update.check` and
`update.auto_restart` in [docs/config.md](../../docs/config.md).

## The check

The daemon asks `GET api.github.com/repos/kccarlos/herdr-sheepdog/releases?per_page=30` 30 s
after it starts and then every 24 h (`update.Run`). `update.Pick` keeps plain `vX.Y.Z` tags only:
`ios-v*` tags (the iPhone app's releases), drafts and prereleases are ignored, so the newest daemon
release is found even when an app release is the newest overall. The answer goes to
`<data_dir>/update-check.json`; a cache younger than a day is used as it is, so a daemon that
restarts often asks GitHub at most once a day. A failed check keeps the last answer.
`update.Compute` compares with the running version. A test build (`v0.2.31-12-g91fb033bb`, from
`git describe`) counts as the release it is based on: 0.2.40 is offered to it, 0.2.31 is not. Go's own
version of a build counts to the next patch (`v0.2.42-0.<time>-<commit>` comes after 0.2.41), so
`update.Base` takes one off: 0.2.42 is offered to it. A build
without a release version (`dev`, a commit, `v0.0.0-…`) never reports an update. This only offers:
nothing is installed before `sheepdog update` or the Update button.

`/api/state` has the result as `update` ([ws-contract.md](ws-contract.md)); `sheepdog status` reads
it from there (from the cache when the daemon is down). Commands that end with a notice (`setup`,
`init`, `doctor`, `pair`, `start`, `open`) print one line about a newer release at most once a day
(`<data_dir>/update-notice.json`), read from the cache: only the daemon and `sheepdog update` ask
GitHub. They also print, every time, "The running sheepdog is vA; vB is installed" when
`/api/hello` shows a daemon on another version than the CLI.

## `sheepdog update`

`runUpdate` checks the latest release (`update.Latest`, as the daemon does). When it is newer than a
released build, `update.Install` installs it for the install kind `detectInstall` reports, asking
nothing:

- **binary** (the installer, a manual download): `sheepdog_<tag>_<GOOS>_<GOARCH>.tar.gz` and
  `checksums.txt` from `/releases/download/<tag>/` (never `latest/`); the sha256 must match the line
  for that file, as in `scripts/install.sh`; the `sheepdog` file is staged in the executable's own
  directory, must answer `version` with the tag, and is renamed over the executable (a rename, never a
  copy into the old file, which would break the code signature on macOS). No signature check yet.
- **homebrew**: `brew update`, then `brew upgrade kccarlos/tap/sheepdog`.
- **herdr plugin**: `herdr plugin update --yes kccarlos.sheepdog` (without `--yes` herdr refuses a
  non-interactive stdin).
- **source**: the steps are printed; nothing is installed. The same for a build without a version
  (`dev`), which cannot be compared. Another test build is replaced by a newer release.

On macOS, Sheepdog.app is upgraded (`brew upgrade --cask kccarlos/tap/sheepdog-app`) only when
`brew list --cask kccarlos/tap/sheepdog-app` succeeds; otherwise brew is not run for it. A failed
cask upgrade is printed and does not stop the daemon's restart.

Then `finishUpdate` restarts a running daemon straight away with `sheepdog restart`'s code, whether
or not anyone is using it, when its `/api/hello` version differs from the tag just installed (or,
when there was nothing to download, from this CLI's version, so it finishes an upgrade made another
way). It ends with one line naming the version the daemon reports after the restart (exit 1 when that
is not the expected one), or the installed program's version when no daemon runs. `update.Install` does not restart, so the daemon can call it too.

`SHEEPDOG_RELEASE_API` replaces `https://api.github.com` and `SHEEPDOG_RELEASE_URL` the download
directory, for a test release server.

Every brew and herdr command `update.Install` runs, the `brew list --cask` check included, goes
through one runner (`command` in install.go); the package's `TestMain` points PATH at an empty
directory, so a test reaches only the fakes it puts there.

## The Update button (`POST /api/update`)

The setup and voice pages' banner, the iPhone app (Settings and the main-screen banner) and the Mac
menu bar app's **Update** item all send `POST /api/update` (a paired device or this computer). It is
`sheepdog update` run by the daemon (`installNow` in `cmd/sheepdog/updater.go`):

- **409** with the reason when the daemon's latest check found nothing newer, the install is a source
  checkout (`can_install` is false in `/api/state`; the clients show `how` instead of a button), or
  an install is already running. 404 on a daemon that cannot update itself.
- Otherwise **202** with the status, and in the background `update.Install` with the daemon's own
  install kind, executable and the tag of its latest check. `/api/state`'s `update.state` is
  `installing` meanwhile; the event log gets `update.installing`, so clients that refresh on events
  read it.
- After the install, the launch path must report a different `version` line; then the daemon
  restarts at once through the update restart below (`daemon.restart`), without waiting for idle.
  When `restart_pending` is already set the install is skipped and it only restarts.
- A failure leaves the daemon running with `update.state = "failed"` and `update.error` (the
  install's or the restart's error), and logs `update.failed`.

The pages poll `/api/state` every 2 s after the click and reload once `update.current` changed. The
Mac app asks its local daemon and follows `/api/state`; when the daemon comes back on another version
and the app bundle on disk is a different version than the running app (a cask upgrade whose quit
did not work; Homebrew reopens an app it quit itself), it relaunches itself. When the daemon does not
answer it opens the release page. The app does not run brew itself.

## The restart after an upgrade made another way

`update.Watch` snapshots the program the daemon was started from at startup: the user-facing path
(argv[0] made absolute, or looked up on PATH), its symlinks resolved, with device, inode, size and
mtime. A Homebrew upgrade retargets the `bin/sheepdog` link to a new Cellar directory; a herdr plugin
update installs into a new folder that `~/.local/bin/sheepdog` links to; both change the resolved
identity. A path that does not resolve at the moment (an upgrade in progress) is not a change.

`update.Restarter` checks every minute. On a change it runs `<launch path> version`, shows
`restart_pending` (and `restart_to`) in `/api/state`, and, with `update.auto_restart` on, restarts
right away, unless the setup page's demo is running. It does not wait for a voice session, an
orchestrator turn or an open approval: a connected voice client reconnects to the new daemon, and an
open question is still on the agent's screen.

How it restarts (`restartForUpdate`):

- **Under the login service** (`XPC_SERVICE_NAME` is the launchd label, or `/proc/self/cgroup`
  puts the process in `sheepdog.service`; `INVOCATION_ID` alone is not enough, since shells started
  from other systemd units inherit it): shut down cleanly and exit with code 75. launchd's `KeepAlive` restarts
  after any exit (10 s throttle); systemd's `Restart=on-failure` needs a non-zero exit, hence 75
  (EX_TEMPFAIL). The unit files did not change, so installed services keep working.
- **Otherwise** (`sheepdog start`, `sheepdog serve` in a terminal): release the single-instance lock,
  flush the log and `syscall.Exec` the launch path with `serve`, `--env-file <absolute path of the
  env file this run loaded>` (an `--env-file` already in the arguments wins) and the same other
  arguments, in the same working directory, with the original environment. The explicit path means a
  `./.env` that was found implicitly is not looked up again. Same pid. A terminal run prints a line first. `daemon.restart {from, to,
  via}` is logged when the restart is asked for.

No loop: `<data_dir>/update-restart.json` records the target; a daemon never restarts into the same
`version` line again within 30 minutes. A new program that reports the same version line as the
running one, or that cannot report one after five tries, or an `exec` that fails (the daemon takes the
lock back and carries on), leaves only the notice.

## The panel after an upgrade

Code: `internal/panelsync` (the logic), `cmd/sheepdog/panel.go` (the daemon's tracker),
`cmd/sheepdog/setup_cmd.go` (the marker), `mods/sheepdog/model/panel-update.js` (the notice). The
user's view is [install.md](../../docs/install.md#updating-the-panel); the key is `panel.auto_update` in
[docs/config.md](../../docs/config.md#panel).

The daemon binary carries the panel and the layout it was built with: the root package's
`herdrsheepdog.Panel` (an `embed.FS` of `mods/sheepdog`, runtime files only) and
`herdrsheepdog.Layout` (`sheepdog-layout/layouts/sheepdog.json`). `mods/sheepdog` is the one source;
`make sync-layout` still produces the copies herdr.dev lists, and `TestEmbeddedPanelMatchesTheModFolder`
fails if the embed and the folder disagree or a runtime file is not embedded.

**The Software factory mod** (`mods/sheepdog-factory`, `gallery/factory`) is made from the same embed
by `internal/modcopy` (`Source.Variant`), with its own `mod.js` and `mod.json`. Setup never adds it.
When its folder is there, setup brings it to its own version (asking first, as for the panel) and
writes the same kind of marker in it. A recorded copy the person edited is replaced only by a yes at
the prompt: setup with no one there keeps it, as the daemon does; from then on the daemon replaces it with the panel, under
the same rules, and `uninstall` removes it when unchanged. A copy without a marker (from the gallery,
before setup ran) is never touched. `/api/state`'s `panel` stays about `mods/sheepdog` only.

**The marker.** `sheepdog setup` (when it installs the panel, or finds it identical to its own) writes
`<herdr-app home>/mods/sheepdog/.sheepdog-install.json`:

```json
{
  "version": "v1.2.3",
  "files": { "main.js": "<sha256>", "model/store.js": "<sha256>" },
  "layout": "<normalized-sha256>",
  "previous_layout": "main",
  "keybinding": { "section": "global", "key": "cmd-shift-s", "command": "sheepdog.focus", "had_file": true }
}
```

`files` is every embedded file as written; `layout` is the normalized hash of `layouts/sheepdog.json`
(`panelsync.LayoutHash`, which strips runtime-mutated `size`, `hidden`, and `active` fields on layout
tree nodes before hashing) when setup wrote it (absent when the user's own layout was kept);
`previous_layout` is the layout `shared.json` showed before setup switched to `"sheepdog"`; and
`keybinding` records any opt-in `keys.json` shortcut setup installed (`previous` restores a replaced
binding on uninstall). If any mod file on disk differs from what the binary ships, no marker is
written. herdr-app tolerates the extra dotfile (`herdr-app check` passes). `version` is for display;
whether an update exists is decided by file hashes, so a development build (`dev`) works too.

**At startup** (`panelTracker.Sync`, a fresh process after the restart for an upgrade; `$HERDR_APP_HOME`
or `~/.config/herdr-app`), with `panel.auto_update` on:

- No `mods/sheepdog` folder: nothing happens, nothing is created.
- Marker present, every file listed in it still matches, and the binary's files differ: the folder is
  replaced (`panelsync.InstallPanel` uses the same staging and swap path). The new tree is built in a
  temporary directory in the herdr-app home (same file system), files that are not ours
  (`gpui-kit.d.ts`, `jsconfig.json`, `.gitignore`) are carried over, files the new version dropped are
  not, and a single-syscall atomic directory swap (`renamex_np(..., RENAME_SWAP)` on macOS,
  `renameat2(..., RENAME_EXCHANGE)` on Linux, falling back to two renames with rollback on filesystems
  that return `ENOSYS`/`ENOTSUP`/`EINVAL`) swaps it in without a missing-directory window.
  `panel.updated {from, to, files, layout}` is logged; a failure logs
  `panel.update_failed` and leaves the old panel.
- The layout is built on this computer (`panelsync.AddBlock`): herdr-app's `layouts/main.json` plus our
  block, in the row `work-body` before its right margin, else at the end of a top row, never twice. The
  marker keeps `layout` (the normalized hash, `LayoutHash`, of what we wrote) and `layout_base` (that of
  the `main.json` it came from). When `main.json`'s hash differs from `layout_base` and the file still
  matches `layout` (sizes, folds and `active` ignored), it is built again, here and on each refresh of
  the panel state, so an herdr-app update is followed without a restart. The frozen layout older
  versions shipped (`sheepdog-layout/layouts/sheepdog.json`, embedded only to recognise it) counts as
  ours. An edited file is never rebuilt; `/api/state` says `layout: "newer"` instead. Changes to
  an edited file edit its text in place (key order, escapes and numbers stay) after a copy to
  `layouts/sheepdog.json.old-<time>`: uninstall takes our block out, and `sheepdog setup` puts it
  back into a layout the marker says we wrote (`panelsync.RestoreBlock`), then records `layout:
  "edited"`, which no hash matches, so the file stays the person's. A layout we did not write is
  kept, with the pointer to `sheepdog setup --layout`; without our block, setup does not switch to it. A `main.json` read halfway through
  herdr-app's write is skipped until the next refresh; only a whole one without a row says
  `no_place`.
- A changed file, a missing file, no marker, a marker that does not parse, or a symlinked folder (a
  development checkout): nothing is written.
- **On `sheepdog uninstall`** (`panelsync.Uninstall`, with `--dry-run` preview): removes `mods/sheepdog`
  only if `.sheepdog-install.json` is present and every file still matches its hash; removes
  `layouts/sheepdog.json` if its normalized hash matches the marker or the old frozen layout, and from
  an edited one only our block (plus any `layouts/sheepdog.json.new` sidecar of older versions); removes or restores the recorded `keys.json` shortcut if still
  pointing at `"sheepdog.focus"`; and switches `shared.json` `"layout"` back to `previous_layout`
  (default `"main"`) only if `"layout"` is still `"sheepdog"`. Modified files are preserved and reported.

**`/api/state`** has `panel` `{installed, version, modified, update_available, auto_update, layout,
layout_base}`
(re-read from disk at most every 10 s, so it follows a user's edits and `sheepdog setup`). The panel
shows "A newer panel is available" when `update_available && (modified || !auto_update)`. A
panel with no marker that is identical to the binary's reports `modified: false, update_available:
false`. `layout` is `"newer"` (herdr-app's window changed under an edited layout) or `"no_place"` (it
has no row for our block); the panel says it once per `layout_base`, and its **Use it** runs
`sheepdog setup --layout` (`panelsync.RebuildLayout`, which keeps the edited file as
`layouts/sheepdog.json.old-<time>`). `sheepdog status` prints the same as a `panel` line. The panel does not read its own version:
the daemon compares the files, which is the same fact and also covers a panel herdr-app has not
reloaded yet.

Tests never touch the real herdr-app: `internal/panelsync` tests use temp homes, and the `cmd/sheepdog`
`TestMain` points `HERDR_APP_HOME` at a temp directory.
