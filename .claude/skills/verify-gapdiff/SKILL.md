---
name: verify-gapdiff
description: Drive the real gapdiff terminal program in pseudo-terminals and capture proof of its behaviour. gapdiff is a Go and Bubble Tea v2 TUI that two people run on two machines to compare a file by a colour and three words. Use this after any change to gapdiff's rounds, screens, keys, fingerprints, file loading or command-line handling, and whenever a claim that "it works" needs evidence from the running binary instead of unit tests.
---

# Verify gapdiff

gapdiff has one user surface: a full-screen terminal program started as `gapdiff <file>`. Two people each run it on their own copy of a file. Every step both screens show three words on a block of colour, with that side's file lines under it. Both people press `s` if the colour and words match and `d` if not. After `q` the program prints its result to stdout.

There is no server, no port, no config and no data directory. gapdiff only reads the file it is given. Any number of instances can run side by side.

All commands below run from the repository root. The helper is `.claude/skills/verify-gapdiff/verify`, called `verify` from here on.

## Launch

Build once per change, then start every drive in its own pseudo-terminal through the helper.

```sh
.claude/skills/verify-gapdiff/verify build
```

`build` compiles gapdiff with `CGO_ENABLED=0`, compiles the harness, and writes four fixture files. It prints `built <path>` when ready. The first build downloads the harness's two Go dependencies, so it needs network access once. gapdiff itself needs none.

Everything lands under `$GAPDIFF_VERIFY_DIR`, default `${TMPDIR:-/tmp}/gapdiff-verify`. Set `GAPDIFF_VERIFY_DIR` to a fresh path when another run might be using the default.

| Path | Holds |
| --- | --- |
| `work/bin/gapdiff` | the binary under test |
| `work/bin/harness` | the pty driver |
| `work/fixtures/` | `base.conf`, `edited.conf`, `crlf.conf`, `same.conf` |
| `evidence/<name>/` | captured screens and transcripts, one folder per drive |

The fixtures are fixed. `base.conf` has 90 lines. `edited.conf` is `base.conf` with line 12 changed, three lines inserted after line 40, line 61 deleted, and a trailing space added to line 75. `crlf.conf` is `base.conf` with CRLF line endings. `same.conf` is a byte-for-byte copy.

There is nothing to tear down between drives. The harness starts gapdiff, drives it, and waits for it to exit.

## Doctor

```sh
.claude/skills/verify-gapdiff/verify doctor
```

Read-only. It checks that both binaries exist, that the build stamp matches the current commit and working-tree diff, that `gapdiff --version` runs, and that the fixtures exist. Every line starts with `ok` or `FAIL`, and it exits 1 on any `FAIL`. Run it first whenever a result looks wrong. A `FAIL build is older than the working tree` means you are about to prove old code. Run `verify build` again.

## Drive

Two commands cover every user path. Both type real keys into a real pty and read the screen through a terminal emulator.

**Two people, two files.** This is the main path.

```sh
verify pair <name> <fileA> <fileB> [cols rows]
```

The harness plays both people. Each round it reads the three words and the colour's name off both screens, and the colour from the background of the cells behind the words. It presses `s` on both if all of them match, `d` on both if not. In a realign round it walks each cursor from the first differing line to the end of the file, reads every fingerprint, and moves both cursors to the closest pair that matches. It stops when both screens show `Result`, saves them, presses `q`, and saves what each process printed. It exits 1 with both screens on stderr if the two sides ever show different step numbers or round kinds, or if a printed name is not the colour behind it. The default size is 80 by 24.

After the drive the helper prints what `diff` says about the two files, then what side A and side B printed. See [features/locate-differences.md](features/locate-differences.md) for how to read `diff` ranges against gapdiff's.

```sh
verify agree <name>
```

`agree` does that comparison for a finished `pair` drive. It turns every range line of `diff-says.txt` into the line each side should print, and checks that each side printed `differs in N places` with exactly those lines in that order. It prints one `ok` or `FAIL` line per side, with a `diff -u` of the lines that differ, and exits 1 on any `FAIL`. It holds only where `diff` and gapdiff should agree: files whose lines differ in content, with every two differences at least three lines apart. CI runs it on the locate journey.

**One person, a fixed key list.** Use it for behaviour that needs no partner: undo, help, cursor limits, layout at a size, quitting.

```sh
verify keys <name> <file> <cols> <rows> [key ...]
```

Each key is one argument. Printable keys are literal: `s`, `d`, `u`, `j`, `k`, `g`, `G`, `n`, `p`, `'?'`, `/`, `q`. Named keys are `up`, `down`, `pgup`, `pgdn`, `home`, `end`, `enter`, `esc`, `ctrl+c`. The harness saves the screen after every key and prints one line per key with the step number, the round kind (`bytes`, `rest`, `search`, `realign`, `done`), the fingerprint, and the cursor line in realign. It presses `q` at the end if gapdiff is still running.

Stable handles on the screen, all plain text:

| Handle | Where | Meaning |
| --- | --- | --- |
| `Step N` | header, right | step counter, equal on both sides when in step |
| `Whole file, exact bytes` | question line | bytes round |
| `Every line, ignoring line endings, BOM and final newline`, `Everything from line N on` or `Everything after line N, where this file ends` | question line | rest round |
| `Line N`, `Lines N to M`, `The lines after line N, where this file ends` or `The first lines, but this file is empty` | question line | search round |
| `Move to where both files agree again` | question line | realign round |
| `Result` | question line | done |
| three words in spaced capitals, then the colour's name in lowercase at the right edge, such as `N I C E   A L A R M   R E V E A L          pink` | colour block | the fingerprint. The block's cell background is its colour. On a narrow terminal, long words print unspaced, such as `INCREASE ACCIDENT CHAMPION     orange`. |
| `│` | file view gutter | a line behind the fingerprint, in every round before the result |
| `▶` | file view gutter | the realign cursor, the first of the three lines behind the fingerprint |
| `≠` | file view gutter | a line on this side that differs, in a place found earlier or between the first differing line and the realign cursor |
| `+ the other side has extra lines here` | file view row | the other side has lines at this place that this side does not have |
| footer line | last row | the keys valid in this state |

The question line is the first line under the header that holds text. The harness reads the round from that line only, because file lines further down can start with the same words.

Command-line paths need no pty. Run `work/bin/gapdiff` directly and capture stdout, stderr and the exit code. See [features/command-line.md](features/command-line.md).

The feature map in [features/](features/README.md) lists every user-facing behaviour with its exact drive. A proof that covers one entry in the map does not cover the others.

## Evidence

Every drive writes to `$GAPDIFF_VERIFY_DIR/evidence/<name>/`. A second drive with the same name replaces that folder.

`pair` writes:

- `transcript.txt`: the block cells read from the emulator, then one line per step with both fingerprints and the key pressed, then both exit codes. A fingerprint reads as the colour of the block's cells, the printed name and the three words, such as `PINK pink NICE ALARM REVEAL`.
- `step1-A.txt`, `step1-B.txt`: the first screens.
- `realign-stepN-A.txt`, `realign-stepN-B.txt`: both screens at the moment the fingerprints matched.
- `done-A.txt`, `done-B.txt`: the result screens.
- `after-quit-A.txt`, `after-quit-B.txt`: what each process printed after `q`.
- `diff-says.txt`: the range lines from `diff fileA fileB`.

`agree` adds `expected-A.txt` and `expected-B.txt`, the place lines it derived from `diff-says.txt`.

`keys` writes `NN-<key>.txt` for the screen after each key, `after-quit.txt`, and `transcript.txt`.

Proof standards for this app:

- Drive the built binary through `verify pair` or `verify keys`. Unit tests and the in-package simulator are not proof of the running program.
- Show the action and the result. For a located difference that means the transcript line where the verdict was `d`, the realign screens, and the printed result on both sides.
- Check the result against an independent source. For line differences that is `diff-says.txt`. For "identical" it is `cmp`. For format-only it is `file` or `od -c | tail` on both files.
- Check both sides. A correct side A does not prove side B.
- Colour is a claim about terminal cells, not text. `transcript.txt` starts with lines like `A block: pink NICE ALARM REVEAL on PINK, rows 6 to 8, column 0 background #F032E6, ...`. The harness names the colour from the cell background, using the eight fingerprint colours, and prints the hex code for any other background. A line saying `has NO background colour` is a failure.
- gapdiff writes no files and opens no sockets. `scripts/check.sh` proves the second by failing if the binary links package `net`. Run it when a change touches dependencies.
- No mocks. Nothing external exists to mock.

## Cleanup

```sh
.claude/skills/verify-gapdiff/verify clean
```

It removes `work/` and keeps `evidence/`. The harness kills only the gapdiff processes it started, and only when a drive fails. Never kill gapdiff by process name. The user may be running their own.

If a drive fails, the harness has already killed its two children. Run `verify clean` and `verify build` before the next attempt only if `verify doctor` reports a `FAIL`.

## Helpers

- `verify` is a POSIX shell script. `verify` with no arguments prints its usage and the two directories it uses.
- `harness/` is a separate Go module, so its dependencies (`creack/pty`, `charmbracelet/x/vt`) stay out of gapdiff's `go.mod` and out of the `net` check. `verify build` compiles it. Call it through `verify`, not directly.
- The harness reads the screen by the handles in the table above. If a change renames a question line, update `question` in `harness/main.go` and that table in the same change. If a change prints the three words or the colour's name in another form or order, update `wordsRe` and `block`. A harness that times out with `timed out waiting for step N` and a healthy-looking screen on stderr usually means a renamed handle.
