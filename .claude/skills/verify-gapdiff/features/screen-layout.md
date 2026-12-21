# Screen layout

Every round shows a header, a question, a solid colour block with three words and the colour's name, this side's file, and a footer with the valid keys. The layout holds down to 60 columns by 16 rows. Below 60 columns or 12 rows the screen shows a notice and takes no answer.

## Sub-features

- `layout-header` shows the file name, line count, size and `Step N`.
- `layout-block` paints three full rows in the fingerprint's colour, or one row on a screen shorter than 24 rows, and prints the three words in bold capitals in the centre of the middle row and the colour's name in lowercase at its right edge. The words are spaced unless that leaves fewer than four columns before the name.
- `layout-file-view` shows this side's lines with line numbers in every round. `│` marks the lines behind the fingerprint, `▶` the realign cursor, and `≠` every place found so far. A row reading `+ the other side has extra lines here` marks lines only the other side has.
- `layout-file-view-scroll` shows a search range from two lines above it. A range too long for the screen keeps its end two thirds down. A result shows the place selected with `n` and `p`.
- `layout-visible-whitespace` makes trailing spaces, tabs and control characters visible.
- `layout-small` keeps the question, the block, the first `≠` line, the footer and at least five file lines on screen at 60 by 16.

## How to get to it (user POV)

- Run `gapdiff <file>` in a terminal of any size from 60 by 16 up.
- Resize the terminal while it runs.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.
- A `locate` drive exists, from `verify pair locate $W/fixtures/base.conf $W/fixtures/edited.conf`.

- **Colour cells.** Read the first two lines of `$E/locate/transcript.txt`. Each reads `<side> block: <name> <WORDS> on <COLOUR>, rows 6 to 8, column 0 background #RRGGBB, text cell background #RRGGBB, text #RRGGBB`. Both backgrounds on a line are equal, and the text colour is `#000000` or `#FFFFFF`.
- **Header and block.** Read `$E/locate/step1-A.txt`. The first row holds `gapdiff`, `base.conf`, `90 lines`, a size and `Step 1`. Row 7 holds three spaced words and then, at the right edge, the colour's name in lowercase. Rows 10 to 23 show lines 1 to 14, each with `│`. The last row is `s same  d different  ? help  q quit`.
- **File view marks.** Read `$E/locate/realign-step17-B.txt`. Lines 41 to 43 carry `≠`, line 44 carries `▶`, lines 45 and 46 carry `│`.
- **Lines in every round.** Run `verify keys rounds $W/fixtures/base.conf 80 24 d d s s d d s s d j s`. Every saved screen from `00-start.txt` on shows file lines under the block. `02-d.txt` asks `Lines 1 to 8` and marks lines 1 to 8 with `│`. `04-s.txt` asks `Lines 1 to 32`, which is too long for the screen, and shows lines 24 to 37 with line 32 on row 18. `10-j.txt` is a realign round with `≠` on line 23 and `▶` on line 24. `11-s.txt` asks `Everything from line 24 on` and still marks line 23 with `≠`.
- **Extra lines row.** Run `verify keys rows-A $W/fixtures/base.conf 80 24 d d s d d s s j s d s s d s s d d s`. These are side A's keys in the `locate` drive up to step 17, where side A realigns at line 41 without moving. `18-s.txt` asks `Everything from line 41 on`, and the row above line 41 reads `+ the other side has extra lines here`.
- **Trailing space.** Read `$E/locate/realign-step33-B.txt`. Line 77 carries `≠` and ends in `·`, the mark for a trailing space.
- **Small terminal, pair.** Run `verify pair locate-small $W/fixtures/base.conf $W/fixtures/edited.conf 60 16`. It ends `done at step 35` with the same printed results as the 80 by 24 run.
- **Small terminal, screen.** Run `verify keys small $W/fixtures/edited.conf 60 16 d d d d d d j`. `$E/small/07-j.txt` has 16 rows at most, no row longer than 60 columns, the question on row 2, `≠  1` and `▶  2` both visible, and the footer on the last row. Every saved screen from `00-start.txt` to `07-j.txt` shows 11 file lines.
- **Control characters.** Run `printf 'a\tb\033[31mred\001\n' > $W/fixtures/ctl.txt` and `verify keys ctl $W/fixtures/ctl.txt 80 24 d d d d d d`. `$E/ctl/06-d.txt` shows line 1 as `a→   b^[[31mred^A`. The tab is `→`, the escape byte is `^[` and byte 1 is `^A`. No text on the screen is red, and the header and footer are intact.

## Gotchas

- The saved screens are plain text. Colour is only provable from the `block:` lines in a `pair` transcript, which read the emulator's cells.
- `has NO background colour` on a `block:` line means the block lost its styling. That is a failure even when the text looks right.
- The harness sets `TERM=xterm-256color` and `COLORTERM=truecolor`, so it proves the colours on a true-colour terminal only. On a terminal with fewer colours, gapdiff shows the nearest colour that terminal has. A 256-colour terminal without `COLORTERM` shows red as grey 242. A 16-colour terminal shows red as grey, shows orange, yellow and pink all as bright red, and shows cyan and blue both as bright blue. Two screens with different colour support can show one fingerprint in two shades. The block prints the colour's name at the right edge, and the name is what two people compare.
- The harness does not resize a running instance. To check a size, start a drive at that size.
- Long lines are cut at the right edge in the file view. A cut line is correct, a wrapped line is a failure.
