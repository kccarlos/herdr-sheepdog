---
kind: breaking
weight: minor
product: computer
docs: config
---
Sheepdog now uses one Gemini key. If you had set several (`GEMINI_API_KEY_1` and so on, or `gemini.api_keys`), it keeps working with `GEMINI_API_KEY` or else the first one it finds; the others are not used any more, and `sheepdog doctor` tells you when some are left.
