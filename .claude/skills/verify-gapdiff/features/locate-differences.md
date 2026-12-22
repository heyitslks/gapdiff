# Locate differences

When the lines differ, gapdiff leads both people to each differing place. It searches for the first differing line with yes or no rounds, lets each person move a cursor to where the files agree again, and repeats until the rest matches. Each side ends with its own list of differing line ranges.

## Sub-features

- `locate-search` narrows to the first differing line with rounds titled `Lines N to M` and `Line N`.
- `locate-realign` shows this side's text with `≠` on differing lines and a cursor `▶` that `j`, `k`, arrows, `PgUp`, `PgDn`, `g` and `G` move.
- `locate-find-words` moves the cursor to the first place that shows three typed words, after `/` in a realign round.
- `locate-insert-delete` reports lines only the other side has as `After line N, the other side has extra lines`.
- `locate-result-list` lists every place on the result screen and browses them with `n` and `p`.
- `locate-printed` prints `<name>: differs in N places` and the list after `q`.

## How to get to it (user POV)

- Each person runs `gapdiff <file>`, and both press `d` at step 1 and step 2.
- Both answer each search round with `s` or `d`.
- At `Move to where both files agree again` each person moves their own cursor until both screens show the same colour and words, then both press `s`.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.
- `diff $W/fixtures/base.conf $W/fixtures/edited.conf | grep '^[0-9]'` prints `12c12`, `40a41,43`, `61d63`, `75c77`.

- **Full run.** Run `verify pair locate $W/fixtures/base.conf $W/fixtures/edited.conf`. The first line reads `done at step 35` with exit codes `0 and 0`.
- **Side A result.** The `A printed` block reads `base.conf: differs in 4 places`, then `Line 12`, `After line 40, the other side has extra lines`, `Line 61`, `Line 75`.
- **Side B result.** The `B printed` block reads `edited.conf: differs in 4 places`, then `Line 12`, `Lines 41 to 43`, `After line 63, the other side has extra lines`, `Line 77`.
- **Agreement with diff.** Run `verify agree locate`. It prints `ok    side A printed the 4 places diff finds` and the same for side B. It reads `diff-says.txt` as `A-range letter B-range`. For `c` both sides list their range. For `a` side A reports `After line <A-range>` and side B lists its range. For `d` side A lists its range and side B reports `After line <B-range>`.
- **Search rounds.** Read `$E/locate/transcript.txt`. Step 3 onward shows `search` lines whose verdicts end in a `realign` line at steps 8, 17, 26 and 33.
- **Realign screens.** Read `$E/locate/realign-step17-A.txt` and `realign-step17-B.txt`. Both show the same colour and words. Side A has `▶` on line 41 and no `≠`. Side B has `≠` on lines 41 to 43 and `▶` on line 44.
- **Result list.** Read `$E/locate/done-B.txt`. It shows `This file differs in 4 places. Browse them with n and p.`, the four entries with `›` on the first, and line 12 marked `≠` in the file view.
- **Browse.** Run `verify keys browse $W/fixtures/edited.conf 80 24 d d d d d d G s n p`. The run reaches `done` at step 8. Compare `$E/browse/08-s.txt`, `09-n.txt` and `10-p.txt`. The `›` marker stays on the only entry and the file view does not break.
- **Find the other screen's words.** Side A of the `locate` drive stands on line 41 in step 17. Read its three words in `$E/locate/transcript.txt`. Run `verify keys find $W/fixtures/edited.conf 80 24 d d d d d d / <letters> enter`, with each letter and each space between the words, `' '`, as one argument. The screen after `/` shows `The other screen's words: _`. The last line of the output reads `cursor at line 44`, with the same fingerprint as side A, still at step 7.
- **Words that are not there.** Run `verify keys find-miss $W/fixtures/edited.conf 80 24 d d d d d d / z o o ' ' z o o ' ' z o o enter esc`. The screen after `enter` shows `No match in this file: zoo zoo zoo`, and the cursor stays at line 1.
- **Your own files.** For a changed feature, make a pair that exercises it and run `verify pair <name> <a> <b>`. Cover an edit on line 1, an edit on the last line, appended lines, and two edits fewer than three lines apart.

## Gotchas

- Line numbers differ between the sides after an insertion or deletion. Equal step numbers are the sync check, not equal line numbers.
- The realign fingerprint covers three lines. Two edits fewer than three lines apart come back as one place that includes the unchanged lines between them. That is intended.
- A one-person `keys` run answers every round itself, so its places are not real differences. `d d d d d d G s` on any file yields one place covering the whole file. Use it only to reach a state, never as proof of location.
- The harness picks the closest matching cursor pair. On files with long runs of identical lines, such as blank lines, that pair can differ from what `diff` picks. Check that lines outside the reported places are equal before calling it a failure.
- `pair` reads every cursor position in each realign round, so a 10,000-line file with a late difference takes minutes. Keep fixtures to a few hundred lines unless the size is the point.
