---
kind: fixed
weight: minor
product: computer
docs: remote-access
---
Turning phone access off with `sheepdog setup` now takes effect at once. Before, a sheepdog started with `sheepdog start` could keep listening on your network, although setup said phone access was off. Setup now says "off" only after the running sheepdog confirms it, and otherwise tells you why it is still on.
