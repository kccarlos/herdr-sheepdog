# sheepdog brand language

*The one document every surface (GitHub, docs, iOS app, web pages) follows.*

## 1. The idea

sheepdog is a border collie wearing a headset. It sits between you and your flock of coding agents, listens to them, and talks to you. Everything in the brand comes from that one picture:

- **Attentive, not busy.** The dog is calm and looks straight at you. The UI does the same: quiet surfaces, one accent, nothing blinking unless an agent needs you.
- **Warm, not corporate.** Cream and charcoal, rounded shapes, a sticker outline. Not slate-blue dashboards, not neon "AI" gradients.
- **The headset is the accent.** Orange appears where the product listens or needs your word. It is not decoration.

Tagline (keep verbatim): **Manage your Herdr agent swarm by voice.**

Second line (keep verbatim): **Brainstorm with your AI personal assistant. Your swarm builds it.**

Short places (browser title, GitHub description, command line, app and package descriptions, the share picture) carry the tagline alone. Large places (the website's front page, the top of the README) carry the tagline with the second line directly under it; the text around them does not say the same thing again.

Wordmark: beside or under the colour logo the name is **sheepdog**, lower case, Outfit 700, letter-spacing -.01em, as at the top left of `/setup`; where the font cannot be loaded, draw it with [`web/static/wordmark.svg`](../../web/static/wordmark.svg) (the same letters as outlines; `sheepdog-wordmark-ink.svg` and `-cream.svg` in `assets/brand/logo/` are its coloured copies: change all three together). Lower case also in code. In sentences, window titles and as the speaker of a line in a conversation it is plain text, **Sheepdog**; **SHEEPDOG** in all caps only in the banner/hero lockup. Never "Sheepdog for herdr" in UI chrome; "for herdr" is a subtitle, used once per surface at most.

## 2. Palette

| Token | Hex | Role |
|---|---|---|
| ink | `#1F1F22` | fur; text on light; dark surfaces are a cooler cousin (`#16181C` bg, `#1F2126` card) |
| cream | `#F5F2EA` | blaze; text on dark; light bg is a warmer cousin (`#FAF8F3`) |
| orange | `#F39C1F` | **the accent.** Buttons, the listening orb, focus rings, links on dark |
| orange-deep | `#D98718` | pressed state; iOS AccentColor in light mode |
| orange-text | `#8A5700` light / `#F5B83D` dark | orange *as words* (AA on both surfaces) |
| slate | `#8E929A` | muted text, dividers, "unknown" |

Rules:
- Text on an orange fill is **ink, never white.**
- One accent per screen. If two things are orange, one of them is wrong.
- Pure `#000`/`#FFF` never appear as surfaces; use ink/cream and their cousins.
- Agent-state colours (blocked amber, working blue, done green, idle grey, thinking purple) are **unchanged in meaning** and now identical on web and iOS. Blocked is amber on both; the web's red-for-blocked is retired. Amber ≈ accent on purpose: "blocked" means "needs you", which is what the accent means.
- Full values, light + dark, in [`web/static/tokens.css`](../../web/static/tokens.css) and [`assets/brand/colors.json`](../../assets/brand/colors.json). Those files are the source of truth, not this table.

## 3. Type

- UI: **Inter** on the web (self-hosted or system fallback), **SF Pro** on iOS. Body 16px / 1.5.
- Display (H1, hero, wordmark): a geometric rounded sans — **Outfit** on the web, `.fontDesign(.rounded)` on iOS. Titles only; never body text.
- Mono: system monospace. Code and transcripts keep their mono; don't theme them orange.
- Weights: 400 body, 500 labels, 600 headings, 700 only for the wordmark.

## 4. Shape and motion

- Radii: 8 / 14 / 22 px, pill for chips and the mic button. Cards use 14.
- The **sticker outline** (3px cream stroke outside a shape, on dark) is the signature detail. Use it on: the logo, the hero mascot, the listening orb when active, and nothing else.
- Motion: one easing (`cubic-bezier(.2,.8,.2,1)`, 200ms). The orb breathes (scale 1→1.04, 2s) only while listening. No bouncing, no confetti, no spinners where a dot will do. The one exception is [the live dog](#the-live-dog) on the project site: it and its flock run, hop and stretch.

## 5. The mascot

Use the mascot sparingly and consistently:

| Asset | Use for |
|---|---|
| `assets/brand/logo/sheepdog-logo-color.svg` | the mark, everywhere it can be shown: README and docs, web page headers and tab icons, home-screen and app icons, splash and About, the herdr panel |
| `assets/brand/logo/sheepdog-logo-mono-currentcolor.svg` | the one-colour logo with the headset, only where the place itself is single-colour. Crop the viewBox to the drawing (`viewBox="299 296 1450 1450"`) |
| `assets/brand/logo/sheepdog-face-currentcolor.svg` | the face without the headset, in one colour: the Mac menu bar |
| `assets/brand/icon/sheepdog-icon.svg` + `assets/brand/icon/AppIcon-1024-dark.png` | iOS app icon (dark background is the canonical one). Also the GitHub repo social preview's left half |
| `assets/brand/illustrations/hero-banner-dark.jpeg` | README hero / repo social preview (1280×640 crop) / docs landing. |
| `assets/brand/illustrations/mascot-states-sheet.jpg` | reference for the four moods: listening, alert, sleeping, celebrating. Use *one* state per empty/status screen (iOS Flock view empty state = sleeping; "all agents done" = celebrating; "sheepdog is listening" = listening; "agent blocked" = alert). Crop single poses from the sheet; do not redraw them |
| [the live dog](#the-live-dog): `site/dog/` and `site/static/herd.js` | the first screen of the project site's front page, and nowhere else |
| the terminal dog: `internal/style/dog.go` (the logo in half blocks) and the small `▐•▾•▌` before a title | the `sheepdog` command at a person's terminal: the large one for `sheepdog` without a command and the first `setup`, the small one on the titles. The accent there is 256-colour 166, readable on light and dark ([0028](../design/0028-cli-look.md)) |

**Colour wherever it can be.** The logo is shown in colour; black-and-white only where the place itself is single-colour (the macOS menu bar template icon, tinted iOS surfaces). A browser tab icon may be mono, but colour is preferred while it reads at 16 and 32 px, and ours does. Every mark wears the headset, except the menu bar face. Never: recolour the dog, flip the headset to the right side, put text over the face, use a different dog, add a gradient.

### The live dog

On the project site's front page the dog moves: it rounds up a small flock of agents, then follows the visitor's pointer or finger. That page is the only place for it. Product screens, the orb, the still logo and the poses on the sheet keep every rule above.

- It is the same dog, in ink and cream, with the headset and the sticker outline. Each agent in its flock shows its state in the agent-state colours.
- It is drawn by code, not by hand, and not from the sheet. Its shape, poses and gaits are Rust in [`site/dog/`](../../site/dog/README.md); the opening, the flock and the ground they stand on are in `site/static/herd.js`. Change them there; never retouch a frame.
- Where the visitor asks for reduced motion it does not come in, and the first screen stays as it is in the HTML. The Pause button on that screen stops it.
- It passes behind the buttons, never in front of them, and the layout never moves for it.

## 6. Voice (copy)

Same voice as the current README, which is already good: short sentences, second person, no hype words. Headings lowercase. "it" for sheepdog, "your agents" for the flock. Keep the existing `→` link convention. Each feature bullet = bold hook + one plain sentence + link.

## 7. Assets

```
assets/brand/logo/           color SVG + PNG, one-colour (currentColor) logo and face SVGs, transparent sticker PNG
assets/brand/icon/           tight-crop SVG, 1024 PNG on dark (canonical)
assets/brand/illustrations/  hero banner (dark, carries the tagline), mascot states sheet
assets/brand/colors.json     colour source for iOS and anything else
web/static/tokens.css        colour source for the web pages (a test keeps both files in step)
```

Web copies live in `web/static/`: `logo-color.svg` and `favicon.svg` are the colour logo cropped to the drawing (`viewBox="269 265 1510 1510"`, as in the herdr mods), `favicon-32.png` is the same at 32 px, `logo-color-132.webp` is a small copy for the error page, `apple-touch-icon.png` is it on `#1B1D22`, and `mascot-asks.webp` is the dog that asks, for the page a browser gets instead of an error (`web/error.html`); the gateway's pages carry the same picture. The project site keeps its own copies under `site/static/`, and `site/favicon.ico` for the root of the domain: `favicon-32.png` and a 48 px rendering of `favicon.svg`. The gateway hands out `apple-touch-icon.png` as `/icon.png` and `/favicon.ico`.
