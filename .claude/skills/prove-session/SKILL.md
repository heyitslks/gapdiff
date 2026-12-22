---
name: prove-session
description: Exhaustively check gapdiff's comparison protocol, the round state machine in internal/session together with the fingerprints in internal/fingerprint and the file reader in internal/text. Use this before finishing any change to those packages, to the round order, the search, the realign cursor, undo, or what a fingerprint covers. It runs the real Go code over every pair of small files and every choice two people could make, and reports a violated property with the two files and the keys pressed.
---

# Prove the session protocol

gapdiff promises that two people who press the same key at every step end with a true answer: the right verdict, and every differing line inside a reported place. A wrong answer here is silent. The screen says "identical" or leaves a line out, and nobody can tell.

The unit tests and the random simulator check the cases someone wrote or a seed happened to hit. This check runs the real `session`, `fingerprint` and `text` packages over every case in seven stated scopes.

Go has no verifier that runs on this code without annotating it, so this is exhaustive bounded checking of the real code, not a proof and not a hand-written model. A pass means the properties hold for every case inside the bounds below. It says nothing about larger files.

## Does your change touch it

Run this from the repository root:

```sh
.claude/skills/prove-session/prove stale
```

It compares the covered files with their recorded contents. The covered files are listed in `.claude/skills/prove-session/covered`:

| File | What the check relies on |
| --- | --- |
| `internal/session/session.go` | `New`, `Prompt`, `Answer`, `Move`, `Find`, `Undo`, the round types and `narrow` |
| `internal/fingerprint/fingerprint.go` | `Bytes`, `Leaves` with `Rest` and `Prefix`, `Window` and `Find`, where a leaf starts and ends, and what `leaf` and `name` feed the hash |
| `internal/text/text.go` | `Load` and `Open`, and how they count lines and find the CR, the BOM and the final newline |
| `internal/text/reader.go` | `Reader` with `Seek` and `WriteLines`, and how they find a line and drop its CR |

`.claude/skills/prove-session/confirmed` records the git blob hash of each covered file as it was when someone last confirmed that the check describes it. It records contents and not a commit, because this repository squash-merges and a branch commit does not survive the merge. CI runs `prove stale` and fails while a covered file differs from the record.

A change to `internal/tui` or `main.go` does not touch this check. Use the `verify-gapdiff` skill for those.

## Run it

```sh
.claude/skills/prove-session/prove
```

It takes about 50 seconds, needs only the Go toolchain in `go.mod`, and exits 0 on a pass. It prints one line per scope, then `RESULT:`, then the stale status. The check is `internal/session/exhaustive_test.go`, built only with the `exhaustive` tag, so `scripts/check.sh` and plain `go test` do not run it.

## What is checked

Each property is one sentence, then the harm if it breaks.

| ID | Property | Harm if broken |
| --- | --- | --- |
| P0 | Within a run, one colour and three words never stand for two different contents in the same kind of round. | Two people see matching screens over different text and press `s`. |
| P1 | After every shared key both sides are at the same step in the same kind of round. | One person compares a search while the other realigns, and the answers mean nothing. |
| P2 | Every run ends. An honest run ends within 400 steps, and a search ends within 16 answers whatever is answered. | The program asks questions forever. |
| P3 | The result is "identical" exactly when the bytes match, "format only" exactly when the lines match and the bytes do not, and "differs" otherwise. Every search stops at the first line that really differs. A file is read as the lines it holds. | The tool says two different files are the same, or the reverse. |
| P4 | Both sides list the same number of places, in order, none empty on both sides, and every line outside the places equals its partner on the other side. | A differing line is not shown, and people believe it matches. |
| P5 | In every realign round the two people can reach at least one pair of cursor positions where the screens match. | The run is stuck with no key that moves on. |
| P6 | Undo back to a realign step restores exactly the screen that was there. | A wrong key cannot be taken back, or taking it back corrupts the run. |
| P7 | No key sequence makes the code panic or show a line range outside the file. | The program crashes or shows garbage. |
| P8 | In a realign round, the three words at a cursor position of one side take the other side to the first position that shows them. If there is none, its cursor stays. The step does not change. | Typing the words says "no match" for lines that are there, or moves to other lines. |

"Honest" means both people press `s` exactly when the two fingerprints are equal. The checker reads both fingerprints from `Prompt()` and compares them, the way two people would.

## Scopes and bounds

| Scope | Every case of | Default bound | Override |
| --- | --- | --- | --- |
| 1 | pairs of files whose lines are `a` or `b`, with every realign choice | up to 8 lines | `GAPDIFF_PROVE_LEN` |
| 2 | pairs of byte encodings of files whose lines are empty or `a`: LF or CRLF, final newline or none, BOM or none | up to 3 lines | fixed |
| 3 | a file of distinct lines against itself with one line changed, inserted or deleted, at every position, with every realign choice | up to 100 lines | `GAPDIFF_PROVE_ONE` |
| 4 | the same with two edits at every pair of positions | up to 18 lines | `GAPDIFF_PROVE_TWO` |
| 5 | key sequences over `s d u j k G` by one person, from the start and after six presses of `d` | up to 7 keys | `GAPDIFF_PROVE_KEYS` |
| 6 | sequences of 16 answers after `d d`, honest or not | 16 answers | fixed |
| 7 | a file of 2,100 distinct lines against itself with one line changed, inserted or deleted at line 1, 6, 1,024 or 1,025, and then no second change, or a change of the last line or of a line next to where a leaf ends | 2,100 lines | fixed |

"Every realign choice" means every pair of cursor positions, reached by pressing `j`, where the two screens match. People are free to pick any of them, so all are explored. Scope 7 explores only the first 4 cursor positions on each side.

Scopes 1, 3 and 4 check P0 to P8 on honest runs. Scope 2 does the same and is where line endings and the BOM enter. Scopes 5 and 6 check P7 and P2 for people who press anything. Scope 7 checks P0 to P7 on honest runs. A fingerprint hashes its lines in leaves of 1,024, and scope 7 is the only one with files longer than one leaf.

Raise a bound when a change makes larger cases interesting, for example `GAPDIFF_PROVE_ONE=300 .claude/skills/prove-session/prove` after changing the first probe of the search. Scope 1 grows by about four times per extra line.

## Not covered

- Files beyond the bounds. Scopes 3 and 7 are the only ones that take the search past its second doubling.
- Files of more than one chunk of 256 KiB, and work that several cores share. Every file in the scopes fits in one chunk, and one core does all the work on it. The tests in `internal/text` compare files whose chunks end at every place in a line break with a plain split. The tests in `internal/fingerprint` compare every kind of fingerprint of files of up to 2 MiB with a plain encoding, on 1 to 16 cores.
- A file that changes while gapdiff runs. The tests in `internal/text`, `internal/tui` and `main_test.go` cover it.
- Fingerprint collisions between unrelated contents. A fingerprint has 36 bits. P0 only shows that no two contents inside one scope collide.
- Runs where the two people press different keys, or press `s` on screens that differ. P1, P3 and P4 are promised for honest runs only.
- Typing the words of a cursor position in the middle of a long file. P8 is checked for the first 4 and the last 4 positions of each realign round, which is every position in scope 2.
- How many steps a run takes. A slower search still passes.
- The screen, the keys' mapping to `Answer`, `Move`, `Find` and `Undo`, and the printed result. Those are `internal/tui` and `main.go`.
- Three or more separate edits in files longer than scope 1's 8 lines, mixed line endings inside one file, and lines containing a CR that is not part of CRLF.

## Read a failure

A failure prints one block:

```
P3 VIOLATED: result is "format only" on side A and "format only" on side B, the files call for "differs"
file A: "a\n"
file B: "b\n"
what the two people did:
  step 1, bytes round: A shows lines 1 to 1, B shows lines 1 to 1, both press d
  step 2, rest round: A shows lines 1 to 1, B shows lines 1 to 1, both press d
  ...
```

The two files are the smallest ones the enumeration reached first, usually one to three lines. Reproduce by hand: write both files to disk and drive them with `verify pair` from the `verify-gapdiff` skill, or read the listed steps against `session.go`.

Decide which of three things it is:

1. **A real bug.** The listed steps are steps real people could take, and the result is wrong for those two files. Report it with the block. Do not loosen the property or shrink the scope to make it pass.
2. **An intended change of behaviour.** The property as written no longer matches what gapdiff should do. Say which property changes and why, change the property in `exhaustive_test.go` and in the table above together, and add or adjust a break in `mutants.go` that the new property catches.
3. **A modeling error.** The checker generated something that cannot exist or judged by a wrong rule. One was found while writing this check: a file whose last line is empty but has no final newline is not a file, and the generator in `TestExhaustiveFormats` now skips it. Fix the checker, and say so in your report.

A build error in `exhaustive_test.go` after an API change in `session`, `fingerprint` or `text` is the third kind. The checker uses only exported names, so a rename there needs the same rename here.

## Show that it can still fail

```sh
.claude/skills/prove-session/prove breaks
```

This copies the working tree to a temporary directory and breaks the real code there in fifteen ways, one at a time. It runs the check with small bounds on each and requires the property that break targets to be reported. It never changes the working tree, and it takes about a minute.

Every line must start with `caught`. The other outcomes:

| Line starts with | Meaning | Do |
| --- | --- | --- |
| `MISSED` | the broken code passed | The check lost its teeth for that property. Fix the check before trusting any pass. |
| `OTHER` | a different property fired first | Usually fine after a real change, but confirm the targeted property can still fail, and retarget the break. |
| `STALE` | the code no longer contains the text that break replaces | The code changed. Update that break's `old` and `new` text in `mutants.go` to the new code. |
| `NO REPORT` | the run failed without naming a property | Usually a build error in the broken variant. Fix the break. |

Each property P0 to P8 has at least one break. When you add a property, add a break for it and see it caught.

## When the covered code changes

1. Run `prove stale` to see which covered files changed.
2. Read the diff of those files against `origin/main` and compare it with the table in "Does your change touch it". If a new exported function, a new round type, or a new input to a fingerprint appeared, the checker does not exercise it until you extend `exhaustive_test.go`.
3. Run `prove`. Handle any failure as described above.
4. Run `prove breaks`. Fix every line that is not `caught`.
5. Only then run `prove confirm`, which rewrites `confirmed` from the files as they are now, and commit it with the change. Never run it to make `NEEDS A LOOK` go away without doing steps 2 to 4.

## Files

- `prove`: the runner. `prove`, `prove stale`, `prove confirm`, `prove breaks`.
- `mutants.go`: the fifteen breaks, each with the property it targets and a sentence saying what it breaks.
- `covered`, `confirmed`: the coverage record.
- `internal/session/exhaustive_test.go`: the checker. Property IDs in its failure messages match the table above.
