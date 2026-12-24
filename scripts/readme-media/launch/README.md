# install.gif

`assets/readme/install.gif` (800 px, about 18 s) shows the install flow. No
page shows it now, and it is not committed.

```sh
scripts/readme-media/launch/install-gif.sh   # needs $GEMINI_API_KEY, vhs, Brave or Chrome
```

Terminal half (vhs): `herdr plugin install kccarlos/herdr-sheepdog` is a
shell function that runs the plugin's real build step
(`scripts/plugin-fetch.sh`) against a local release folder, because there is
no GitHub release yet; then the real `sheepdog setup`. Browser half
(`../cdprec.go`, headless): the real `/setup` page of the daemon it started,
on port 7790 in a throwaway HOME. `setup-page.js` types a placeholder key
while the daemon validates the real key from `$GEMINI_API_KEY` (never on
screen or in a file that outlives the run), turns every address into
192.168.1.20 and swaps the pairing QR for a dummy one. The login-service box
is never ticked.
