# Architecture

gapdiff is one Go program. It reads one file, asks one person a series of questions on a terminal, and prints a result. Two people run it on two machines, and the only link between the two runs is what the people say to each other.

## The parts

```text
main.go ── opens the file ──> internal/text ── lines ──> internal/session ── prompt ──> internal/tui ──> terminal
                                                              │                              ▲
                                                              └── internal/fingerprint       └── key presses
```

| Part | What it does | What it depends on |
| --- | --- | --- |
| `main.go` | Parses the arguments, opens the file, starts the screen, and prints the result on exit. It embeds the license texts for `--licenses`. | `internal/text`, `internal/tui`, Bubble Tea |
| `internal/text` | Reads the file, splits its bytes into lines, and checks that the file has not changed at every later read. It strips a UTF-8 byte order mark and one CR at the end of each line, and records these format facts. | The standard library |
| `internal/fingerprint` | Turns the file or a range of its lines into one of 8 colours and 3 of 2048 words. These are 36 bits of a SHA-256 digest. | `internal/text` and the embedded BIP 39 word list |
| `internal/session` | Holds one side of a comparison: the current round, the places found so far, and the history for undo. | `internal/text`, `internal/fingerprint` |
| `internal/tui` | Draws each prompt of the session and turns key presses into answers. It makes every byte of the file visible before it reaches the terminal. | `internal/session`, Bubble Tea, Lip Gloss |

`internal/text`, `internal/fingerprint` and `internal/session` open no file and write nothing. They read through the `io.ReaderAt` that they are given, take answers, and return values. That is what lets the tests, the fuzz targets and the exhaustive check run them without a terminal.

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

A fingerprint is the first 36 bits of a SHA-256 digest, the root. The input of the root is the name of the kind of round, a flag in some rounds, and then the SHA-256 digests of the leaves, in order. A leaf is a piece of what the round covers. All leaves of a long file can be hashed at the same time.

| Round | Name | Flag | A leaf is |
| --- | --- | --- | --- |
| Bytes | `gapdiff bytes` | None | 256 KiB of the file, as it is on disk |
| Rest | `gapdiff rest` | None | 1,024 lines |
| Search | `gapdiff prefix` | Whether the round asks about more lines than the file has | 1,024 lines |
| Realign | `gapdiff window` | Whether the window has fewer than 3 lines | 1 line |

- The last leaf is shorter if the round covers no whole number of leaves. A round that covers nothing has no leaf.
- Lines are counted from the anchor, not from the start of the file. The two sides can have a different number of lines before the anchor, and their leaves must still hold the same lines.
- A line goes into a leaf without its line break and without one CR before that, and is followed by one LF. A line holds no LF, so the lines `ab`, `c` and the lines `a`, `bc` give different leaves.
- The name goes in as its length in 8 bytes, the highest first, and then its bytes. It makes the same lines give different fingerprints in a search and in a realign. The flag is one byte, 0 or 1.
- The first 3 bits of the root choose the colour, and the next three groups of 11 bits choose the words.

A Rest round and all search steps after it have the same anchor, so `Leaves` in `internal/fingerprint` keeps the digests. A search step hashes at most one leaf, the shorter one at its end.

The format has no version in it. A change to it changes the colours and words, so it is a breaking change.

### How the file is read

`Open` in `internal/text` reads the file once, in chunks of 256 KiB and on every core. For each chunk it keeps the SHA-256 digest that the Bytes round needs, the number of LFs before the chunk, and a 64-bit check. The file itself stays on disk.

Every later read goes through one function, `read` in `internal/text/reader.go`. It reads a whole chunk again and compares the check before any byte of the chunk is used. The check is not a SHA-256, because it has to be fast and never leaves the process. It uses a random seed for each run.

If the check fails, if the chunk is shorter than before, or if the read fails, the document has an error from then on. The screen then shows the error in place of a fingerprint, takes no key but `q` and `Ctrl+C`, and gapdiff exits 2.

## Properties the design depends on

- **No shared state between the two machines.** Nothing synchronises the two runs except the people. The step number on the screen is how they notice that they are out of step.
- **Deterministic.** The same file and the same keys give the same screens on every platform and on any number of cores. gapdiff reads no configuration.
- **No network and no writes.** The binary does not link Go's `net` package, except for start-up code on Windows that `scripts/build.sh` names. gapdiff opens one file for reading.
- **The file is not in memory.** `main.go` accepts only a regular file, opens it once, and keeps it open until gapdiff exits. The exception is a file that says it has 0 bytes, such as one in `/proc`. gapdiff reads that one to its end and keeps it in memory.
- **One goroutine owns the state.** Other goroutines only hash or search parts of the file. The call that starts them waits for them to end, and none of them runs between two key presses.
- **The screen cannot be driven by the file.** `visible` in `internal/tui/visible.go` replaces control characters, invalid UTF-8, format characters and line or paragraph separators with visible codes.

## Build and release

`scripts/build.sh` builds one static binary for one platform with `CGO_ENABLED=0` and `-trimpath`, and fixes every setting that changes the bytes. `scripts/release.sh` builds the six archives and `SHA256SUMS`. The same commit gives the same archives on Linux, macOS and Windows, and CI compares them on every change.

A release starts when the maintainer merges the release pull request. [release.yml](../.github/workflows/release.yml) tags the commit and calls [build.yml](../.github/workflows/build.yml), which builds the archives, attests their provenance, and signs `SHA256SUMS` with Sigstore. The workflow then downloads the release and verifies it with `scripts/verify-release.sh` before it publishes.

[ASSURANCE.md](ASSURANCE.md) argues why this design meets the security requirements.
