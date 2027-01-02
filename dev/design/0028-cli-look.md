# 0028. The look of the command line

Design record · Implemented for status, projects, doctor, help, pair, update and the end of setup · Checked on Linux on 2027-01-01; not yet seen in a real Mac terminal

The command printed plain text with one weight for everything. A person now gets **an order, empty lines, weight and one accent**; a script, an agent or a file gets the same bytes as before. It is ordinary output: no full-screen program, no frames, no animation, and the terminal is never asked anything.

## Three questions

`internal/style` answers them for each stream, from the stream and its environment:

| Question | Yes when | Otherwise |
|---|---|---|
| **Styled?** | a terminal; `TERM` set and not `dumb`; none of `SHEEPDOG_PLAIN`, `SHEEPDOG_RUN_TOKEN`, `CI`, `AI_AGENT`, `CLAUDECODE`, `CODEX_CI` | today's text, byte for byte: the old printers are untouched, and each command has one branch |
| **Colour?** | `NO_COLOR` unset, and 256 colours (`TERM` has `256color`, or `COLORTERM` is set) | no escape code at all; the order and the signs stay |
| **UTF-8?** | the locale says so, and `TERM` is not `linux` | `[o.o] ok x ! - * ->`; `·` and curly quotes become plain ones |

- `FORCE_COLOR` is ignored: a pipe is always plain.
- An agent in a herdr pane *is* at a terminal, so the daemon sets `SHEEPDOG_PLAIN=1` in the panes it opens for agents (`herdr.PaneEnv`). The phone's shell is a person's and does not get it. An agent that types into an ordinary shell cannot be recognised, so **the styled text holds every fact in words**, and `--json` stays the way for agents.

## Rules

1. The title is the small dog and the answer, never the command just typed.
2. What is wrong comes first, each problem with its own way out under it: `→` and the command, or the words. One closing next step only when nothing is wrong.
3. A sign always stands beside a word. Only signs, the arrow and the dog's headset have a colour.
4. Nothing is said that the code does not know: model ids, not names; "up to date" only after a check; "should" for a browser.
5. Nothing is cut. Under 60 columns a text goes below its name. A command, path or address is never broken by us, so it can be copied.
6. Names and errors come from outside. `internal/style` cleans every value it prints, so they cannot move the cursor or hide text.

## Colours

One set for every background, because a terminal does not say which it has. Contrast on each:

| | White | Black | Solarized light | Solarized dark |
|---|---|---|---|---|
| accent, 166 `#d75f00`: `!`, `→`, the headset | 3.8 | 5.5 | 3.5 | 4.0 |
| muted, 244 `#808080`: labels only, never a fact | 3.9 | 5.3 | 3.7 | 3.8 |

Words keep the terminal's own colour. ✓ and ✗ are the theme's green and red. Bright black is never used: in Solarized dark it is the background.

The large dog is the logo in 26 by 16 pixels, two to a cell, in fixed colours (fur 236, cream 255, orange 214). Its cream sticker line keeps the fur visible on black and disappears on white. It greets twice: `sheepdog` without a command, and the first `setup`. It needs colour, UTF-8 and 44 columns; anything else gets no large dog.

## Not styled, on purpose

`version`, `logs`, `config show`, `dev …`, every `--json` and `--report`: people paste and pipe them. `start`, `stop`, `open`, `keys`, `connect`, `factory …` and the one-line errors: short, and they already say what to do. The questions of `setup` and `init`: nobody has drawn them yet. The pairing code keeps its own colours also with `NO_COLOR`, or it would not scan.
