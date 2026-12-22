---
kind: fixed
weight: minor
product: computer
---
On Linux, setup and `sheepdog doctor` now find herdr-app and herdr-core in the terminal that just installed them. `sheepdog service install` no longer breaks stop, restart and update while Sheepdog runs in the background: it changes nothing and tells you to run `sheepdog stop` first (on Mac too). The voice page no longer ends lines in "undefined", and uninstall removes the herdr-app panel.
