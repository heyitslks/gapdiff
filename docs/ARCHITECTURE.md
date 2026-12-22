# Architecture

gapdiff is one Go program. It reads one file, asks one person a series of questions on a terminal, and prints a result. Two people run it on two machines, and the only link between the two runs is what the people say to each other.

## The parts

```text
main.go ── reads the file ──> internal/text ── lines ──> internal/session ── prompt ──> internal/tui ──> terminal
                                                              │                              ▲
                                                              └── internal/fingerprint       └── key presses
```

| Part | What it does | What it depends on |
| --- | --- | --- |
| `main.go` | Parses the arguments, reads the file, starts the screen, and prints the result on exit. It embeds the license texts for `--licenses`. | `internal/text`, `internal/tui`, Bubble Tea |
| `internal/text` | Splits the file's bytes into lines. It strips a UTF-8 byte order mark and one CR at the end of each line, and records these format facts. | The standard library |
| `internal/fingerprint` | Turns bytes or a range of lines into one of 8 colours and 3 of 2048 words. These are 36 bits of a SHA-256 digest. | The standard library and the embedded BIP 39 word list |
| `internal/session` | Holds one side of a comparison: the current round, the places found so far, and the history for undo. | `internal/text`, `internal/fingerprint` |
| `internal/tui` | Draws each prompt of the session and turns key presses into answers. It makes every byte of the file visible before it reaches the terminal. | `internal/session`, Bubble Tea, Lip Gloss |

`internal/text`, `internal/fingerprint` and `internal/session` have no input or output. They take bytes and answers, and return values. That is what lets the tests, the fuzz targets and the exhaustive check run them without a terminal.

The other Go code in the repository is not in the binary. `scripts/archive` packs a release archive, `scripts/notices` writes `THIRD_PARTY_NOTICES`, and `.claude/skills` holds the exhaustive check of the protocol and a test program that drives two copies of the binary in pseudo-terminals.

## The comparison protocol

A session is a state machine. Its state is a function of its own file and of the answers it was given, and of nothing else. Two sessions that get the same answers are therefore in the same round at the same step, each over its own file.

Each round shows a fingerprint. Both people answer `s` if the two fingerprints are the same and `d` if they differ.

| Round | The fingerprint covers | On `s` | On `d` |
| --- | --- | --- | --- |
| Bytes | The whole file, byte for byte | Done: identical | Rest |
| Rest | Every line from the anchor to the end of the file | Done | Search |
| Search | The next 8, 16, 32 and more lines after the anchor, then half of the remaining range each time | The first difference is after this range | The first difference is inside this range |
| Realign | The 3 lines at this side's cursor | The files agree again from here. Record the place, then Rest from the cursor | Not offered. The people move their cursors instead |
| Done | Nothing. The screen shows the result | | |

The search ends at the first line that differs. The session then enters Realign. Each person moves a cursor on their own side until both screens show the same fingerprint. A person can also type the three words on the other screen, and `Find` moves the cursor to the first place on this side that shows them. Like any cursor move, that is not a step. The lines between the first differing line and the cursor become one place that differs. The anchor moves to the cursor, and the comparison continues with Rest.

Undo restores the previous snapshot of the round and the places. Each answer pushes one snapshot.

### What a fingerprint hashes

A fingerprint is the first 36 bits of a SHA-256 digest. The input starts with the name of the kind of round, so that the same lines give different fingerprints in a search and in a realign. Each line is written as its length in 8 bytes and then its bytes, so that the lines `ab`, `c` and the lines `a`, `bc` give different inputs. A search or realign fingerprint also covers one flag that says whether the file ended inside the range.

## Properties the design depends on

- **No shared state between the two machines.** Nothing synchronises the two runs except the people. The step number on the screen is how they notice that they are out of step.
- **Deterministic.** The same file and the same keys give the same screens on every platform. gapdiff reads no configuration.
- **No network and no writes.** The binary does not link Go's `net` package, except for start-up code on Windows that `scripts/build.sh` names. gapdiff opens one file for reading.
- **The whole file is in memory.** `main.go` accepts only a regular file and reads it once.
- **The screen cannot be driven by the file.** `visible` in `internal/tui/visible.go` replaces control characters, invalid UTF-8, format characters and line or paragraph separators with visible codes.

## Build and release

`scripts/build.sh` builds one static binary for one platform with `CGO_ENABLED=0` and `-trimpath`, and fixes every setting that changes the bytes. `scripts/release.sh` builds the six archives and `SHA256SUMS`. The same commit gives the same archives on Linux, macOS and Windows, and CI compares them on every change.

A release starts when the maintainer merges the release pull request. [release.yml](../.github/workflows/release.yml) tags the commit and calls [build.yml](../.github/workflows/build.yml), which builds the archives, attests their provenance, and signs `SHA256SUMS` with Sigstore. The workflow then downloads the release and verifies it with `scripts/verify-release.sh` before it publishes.

[ASSURANCE.md](ASSURANCE.md) argues why this design meets the security requirements.
