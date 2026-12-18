# Screen layout

Every round shows a header, a question, one solid colour block with the colour name and three words, and a footer with the valid keys. Realign and result screens add a view of this side's file. The layout holds down to 60 columns by 16 rows.

## Sub-features

- `layout-header` shows the file name, line count, size and `Step N`.
- `layout-block` paints the whole block row in the fingerprint's colour and prints the colour name as text.
- `layout-file-view` shows line numbers, `≠` on differing lines, and `▶` with two `│` on the three lines behind the fingerprint.
- `layout-visible-whitespace` makes trailing spaces, tabs and control characters visible.
- `layout-small` keeps the question, the block, the first `≠` line and the footer on screen at 60 by 16.

## How to get to it (user POV)

- Run `gapdiff <file>` in a terminal of any size from 60 by 16 up.
- Resize the terminal while it runs.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.
- A `locate` drive exists, from `verify pair locate $W/fixtures/base.conf $W/fixtures/edited.conf`.

- **Colour cells.** Read the first two lines of `$E/locate/transcript.txt`. Each reads `<side> block: <COLOUR>, column 0 background #RRGGBB, text cell background #RRGGBB, text #RRGGBB`. Both backgrounds on a line are equal, and the text colour is `#000000` or `#FFFFFF`.
- **Header and block.** Read `$E/locate/step1-A.txt`. The first row holds `gapdiff`, `base.conf`, `90 lines`, a size and `Step 1`. The block holds a spaced colour name and three spaced words. The last row is `s same  d different  ? help  q quit`.
- **File view marks.** Read `$E/locate/realign-step17-B.txt`. Lines 41 to 43 carry `≠`, line 44 carries `▶`, lines 45 and 46 carry `│`.
- **Trailing space.** Read `$E/locate/realign-step33-B.txt`. Line 77 carries `≠` and ends in `·`, the mark for a trailing space.
- **Small terminal, pair.** Run `verify pair locate-small $W/fixtures/base.conf $W/fixtures/edited.conf 60 16`. It ends `done at step 35` with the same printed results as the 80 by 24 run.
- **Small terminal, screen.** Run `verify keys small $W/fixtures/edited.conf 60 16 d d d d d d j`. `$E/small/07-j.txt` has 16 rows at most, no row longer than 60 columns, the question on row 2, `≠  1` and `▶  2` both visible, and the footer on the last row.
- **Control characters.** Run `printf 'a\tb\033[31mred\001\n' > $W/fixtures/ctl.txt` and `verify keys ctl $W/fixtures/ctl.txt 80 24 d d d d d d`. `$E/ctl/06-d.txt` shows line 1 as `a→   b^[[31mred^A`. The tab is `→`, the escape byte is `^[` and byte 1 is `^A`. No text on the screen is red, and the header and footer are intact.

## Gotchas

- The saved screens are plain text. Colour is only provable from the `block:` lines in a `pair` transcript, which read the emulator's cells.
- `has NO background colour` on a `block:` line means the block lost its styling. That is a failure even when the text looks right.
- The harness sets `TERM=xterm-256color` and `COLORTERM=truecolor`. It does not prove 16-colour terminals. The colour name as text is what covers those.
- The harness does not resize a running instance. To check a size, start a drive at that size.
- Long lines are cut at the right edge in the file view. A cut line is correct, a wrapped line is a failure.
