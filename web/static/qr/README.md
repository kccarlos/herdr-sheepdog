# qr

Reads a QR code where the browser has no `BarcodeDetector` of its own (Safari, Firefox). `web/voice/scan.js` loads it when the scanner opens, not before. Unchanged files of the npm package [qr](https://github.com/paulmillr/qr), used here under MIT ([LICENSE](LICENSE)). It makes no network request and uses neither eval nor WebAssembly.

| File | Package | sha256 |
|---|---|---|
| decode.js | qr 0.7.2 | 9d7c0bb9a53cf58db5499b437a92512847d560d2ac20eebfb17b1e3820552f29 |
| index.js (tables that decode.js imports) | qr 0.7.2 | 3e3d38c37ecc5691b1edcc5b0dd6882b78280dc7f2130168bd7df074d1b21e47 |

To update: copy the same files of the new version here, change this table, and run `make test-web`.
