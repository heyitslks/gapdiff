# Whole-file verdict

Two people learn in one or two steps whether their files are byte for byte identical, or have the same lines and differ only in line endings, byte order mark or final newline.

## Sub-features

- `verdict-identical` ends at step 2 with `I D E N T I C A L` when the bytes match.
- `verdict-format-only` ends at step 3 with `S A M E   T E X T ,   D I F F E R E N T   F O R M A T` and a table of this side's format facts.
- `verdict-printed` prints the same result to stdout after `q`.

## How to get to it (user POV)

- Each person runs `gapdiff <file>` on their copy.
- Step 1 asks `Whole file, exact bytes`. Both press `s` when the colour and words match.
- If they differ both press `d`. Step 2 asks `Every line, ignoring line endings, BOM and final newline`. Both press `s` when that matches.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.
- `cmp $W/fixtures/base.conf $W/fixtures/same.conf` prints nothing.
- `file $W/fixtures/crlf.conf` mentions `CRLF line terminators`.

- **Identical files.** Run `verify pair identical $W/fixtures/base.conf $W/fixtures/same.conf`. The first line reads `done at step 2` with exit codes `0 and 0`. Both printed results read `<name>: identical on both machines`. `$E/identical/transcript.txt` has one step line, a `bytes` round with equal fingerprints and `-> s`.
- **Identical result screen.** Read `$E/identical/done-A.txt`. It shows `Result`, `The file is byte for byte the same on both machines.` and `I D E N T I C A L`. Under the block it shows lines 1 to 14 of the file with no marks.
- **Format only.** Run `verify pair format $W/fixtures/base.conf $W/fixtures/crlf.conf`. The first line reads `done at step 3` with exit codes `1 and 1`. The transcript shows step 1 `bytes` with different fingerprints and `-> d`, then step 2 `rest` with equal fingerprints and `-> s`.
- **Format facts differ per side.** Read the printed results. Side A lists `Line endings     LF` and `Size             2322 bytes`. Side B lists `Line endings     CRLF` and `Size             2412 bytes`. Both list `Lines            90`.
- **Format result screen.** Read `$E/format/done-B.txt`. It shows `Same lines. Compare the format facts with the other screen.` above the same facts table, and lines 1 to 8 of the file under the table.
- **Other format differences.** Build two more files and drive each against `base.conf`. Run `printf '\357\273\277' | cat - $W/fixtures/base.conf > $W/fixtures/bom.conf` and `verify pair format-bom $W/fixtures/base.conf $W/fixtures/bom.conf`. Side B lists `Byte order mark  yes`. Run `printf %s "$(cat $W/fixtures/base.conf)" > $W/fixtures/nonl.conf` and `verify pair format-nonl $W/fixtures/base.conf $W/fixtures/nonl.conf`. Side B lists `Final newline    no`. Both end at step 3.

## Gotchas

- A trailing space is not a format difference. It is a line difference and belongs to [locate differences](./locate-differences.md).
- The format-only result has no fingerprint to compare. People compare the facts table by eye, so the proof must show both sides' tables.
- `done at step N` counts the result screen as a step. One answered round ends at step 2.
- The step 1 fingerprints of `base.conf` and `crlf.conf` differ and the step 2 fingerprints match. If step 1 matches, the fixture lost its CRLF endings.
