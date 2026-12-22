# Security assurance case

This page states what you can and cannot expect from gapdiff in terms of security, and argues why gapdiff meets those requirements. [ARCHITECTURE.md](ARCHITECTURE.md) describes the parts that this page names.

## Security requirements

You can expect these four things.

1. **A true answer.** If both people press `s` exactly when their screens show the same colour and words, gapdiff reports "identical" only for files with the same bytes, and every line that differs is inside a reported place.
2. **A file cannot take over the program or the terminal.** No file content and no file name makes gapdiff crash, hang, or write a control sequence to the terminal.
3. **No side effects.** gapdiff reads the one file you name. It writes no file and opens no network connection.
4. **A release that verifies came from this repository.** An archive whose signature or provenance verifies as the README describes was built by the release workflow of `heyitslks/gapdiff` from the tagged commit.

You cannot expect these things. The README's [Limits](../README.md#limits) section states them for users.

- **Protection against a crafted collision.** A fingerprint has 36 bits. An attacker who can edit a file and try about 69 billion versions can make a different file show the same colour and words at one step.
- **Protection on a machine that the attacker controls.** gapdiff trusts the operating system, the terminal, and the binary that runs.
- **Protection against a person who presses the wrong key or misreads a word.** The step number and undo help two honest people to stay in step. They do not detect a person who lies.
- **A visible difference in every line that differs.** Letters that look alike in two scripts, and an accented letter written as one character or as two, look the same on the screen. Their fingerprints differ, so gapdiff still reports the line.
- **Secrecy.** gapdiff shows the file on the screen, and the people read fingerprints aloud.

## Threat model

| Who | What they can do | What they want |
| --- | --- | --- |
| The author of a file | Choose every byte of the file and its name, on one machine or on both | Crash or hang gapdiff, draw a false screen through terminal control sequences, or make a changed file pass as identical |
| An attacker on the network or on a mirror | Change an archive, `SHA256SUMS`, or a signature file on its way to the user | Get the user to run a changed binary |
| An attacker in the supply chain | Publish a bad version of a Go module or of a GitHub Action, or open a pull request | Get code into a signed release |

The two people, their keyboards, their voices, and their machines are trusted.

## Trust boundaries

| Boundary | What crosses it | What guards it |
| --- | --- | --- |
| File to program | The bytes of the file and the file name from the command line | `load` in `main.go` accepts only a regular file. `internal/text` accepts any bytes, and every byte sequence has a defined meaning as lines. |
| Program to terminal | The file's lines, the file name, the result | `visible` in `internal/tui/visible.go`. It passes printable characters and replaces everything else with a visible code. |
| Keyboard to program | Key presses | `key` in `internal/tui/model.go` acts on a fixed list of keys and ignores every other key. |
| Person to person | A colour, three words, a step number | Nothing technical. This is the channel that gapdiff exists to keep small. |
| Source to release | The tagged commit, the Go toolchain, the Go modules | The branch ruleset, pinned actions, `go.sum`, the reproducible build, and the isolated signing job in `build.yml` |
| Release to user | The archives and their signature files | The verification steps in the README |

## Why each requirement holds

### A true answer

- The session is a deterministic function of the file and the answers. Two honest people are therefore always in the same round.
- A fingerprint input names its kind of round and ends each line with an LF, which no line contains, so two different sequences of lines never give the same hash input. What remains is a chance collision in 36 bits, about 1 in 69 billion per step.
- The first step compares all bytes, so "identical" is reported only after a fingerprint of the whole file matched.
- The exhaustive check in `.claude/skills/prove-session` runs the real `session`, `fingerprint` and `text` packages over every pair of files in seven stated scopes and requires nine properties, among them the right verdict and that no differing line is outside a place. Its guide lists the bounds and what it does not cover. CI runs it, and CI runs 15 planted defects against it to show that it can fail.
- A random simulator and the unit tests cover larger files than the exhaustive check does.
- gapdiff reads parts of the file again at later steps. `read` in `internal/text/reader.go` compares each part with a 64-bit check from the first read, so a file that changes while gapdiff runs ends in an error and not in a fingerprint of mixed contents. Tests change and cut a file in every kind of round.

### A file cannot take over the program or the terminal

- Go checks every index and every nil pointer at run time. The binary has no cgo and the program imports no `unsafe`, so a defect ends in a panic and not in memory corruption.
- Three fuzz targets feed arbitrary files, file names, keys and terminal sizes to the loader, the session and the screen. CI fuzzes each for 30 seconds on every change, and failing inputs become regression tests.
- Every line and the file name pass through `visible` before they reach the terminal. The result that gapdiff prints on exit takes the file name through `visible` as well.
- `load` in `main.go` opens the path once, without waiting, and checks the open file. It reads only a regular file, so a read cannot block on a pipe or a device.
- An option that gapdiff does not know is printed with its control characters escaped, so a file name that starts with `-` cannot write to the terminal either.
- One goroutine owns the state of the comparison. The goroutines that hash and search the file each write to their own part of the result, and share only a task counter, the first match and the error, which are atomic. CI runs the tests with the race detector.

### No side effects

- gapdiff's own code calls no function that creates, writes or removes a file.
- Bubble Tea writes a trace file when `TEA_TRACE` is set, and a panic log when `TEA_DEBUG` is set. `run` in `main.go` unsets both before it starts the screen, and a test checks that a run with both set leaves no file. No other code in the binary opens a file that an environment variable names.
- `scripts/build.sh` fails the build if the binary links a function of Go's `net` package, so a dependency cannot add a connection without a red build.

### A release that verifies came from this repository

- The branch ruleset lets a change reach `main` only through a pull request, with a signed commit and a CodeQL scan that reports no error. The maintainer merges a pull request only when every CI job has passed.
- Every GitHub Action is pinned to a commit. Dependabot proposes updates only after a version is 7 days old, and the dependency review workflow checks each update.
- The release build runs in a reusable workflow with no cache, apart from the job that signs. The signature is a Sigstore signature bound to that workflow in this repository on `main`. No long-lived signing key exists.
- The build is reproducible, so anyone can rebuild a tag and compare `SHA256SUMS`.
- The release workflow verifies the uploaded files the way a user would, online and offline, before it publishes.

## Secure design principles

These are the principles of Saltzer and Schroeder.

| Principle | How gapdiff applies it |
| --- | --- |
| Economy of mechanism | About 1,600 lines of Go in the binary's own packages. No configuration, no plugins, no network, one input file. |
| Fail-safe defaults | The first verdict is "differs" unless the fingerprint of all bytes matched. An argument that is not a regular file is refused. A key that is not in the list does nothing. |
| Complete mediation | Every byte that reaches the terminal from the file passes through `visible`. No other path from the file to the screen exists. |
| Open design | The protocol, the hash input and the word list are public. Nothing depends on a secret. |
| Separation of privilege | The ruleset requires a pull request and a CodeQL scan for a change, and the maintainer merges only on green CI. A release needs the merge of the release pull request and the release workflow. The build job has no permission to sign, and the job that signs runs no code from the repository. |
| Least privilege | gapdiff needs read access to one file and a terminal. Every workflow starts with no permissions, and each job gets only the permissions that it names. |
| Least common mechanism | The two runs share nothing. A run shares no state with other processes or other runs. |
| Psychological acceptability | One key per step, the same key on both sides. Colour is never the only signal, because the three words carry all 33 remaining bits and the colour 3. |

## Common weaknesses

| Weakness | Why it does not apply, or what counters it |
| --- | --- |
| Memory corruption: out-of-bounds read or write, use after free, null dereference (CWE-787, CWE-125, CWE-416, CWE-476) | Go is memory-safe. No cgo, no `unsafe`. Fuzzing and the exhaustive check look for panics. |
| Injection into the terminal (CWE-150, CWE-74) | `visible` encodes all output that comes from the file. |
| Command, SQL or code injection (CWE-78, CWE-89, CWE-94) | gapdiff starts no process, has no database, and evaluates nothing. |
| Path traversal and unintended file access (CWE-22) | gapdiff opens only the path that the user typed, for reading. |
| Uncontrolled resource consumption (CWE-400) | gapdiff keeps the file on disk and needs about 20 MB of memory for most files. Only a regular file is accepted. The screen reads only the start of a long line and the blanks at its end. gapdiff refuses a file larger than 16 GB, and reads no more than the size the file had when gapdiff opened it. A file whose size is 0 when gapdiff opens it, such as one in `/proc`, is read to its end into memory, without a limit. A file that switches between LF and CRLF on every line needs up to 15 times its size in memory, so a file below the limit can still need more memory than the machine has. The Limits section states this. |
| Integer overflow (CWE-190) | Line counts and offsets are Go `int`, 64 bits on every supported platform, and bounded by the largest file that gapdiff accepts, 16 GB. |
| Missing or broken authentication, authorisation, and secrets handling (CWE-287, CWE-862, CWE-798) | gapdiff has no users, no privileges and no secrets. |
| Weak cryptography (CWE-327, CWE-328) | SHA-256. The cut to 36 bits is a stated limit, not a hidden one. |
| Race condition (CWE-362) | One goroutine owns the state of the comparison, and what the others share is atomic. CI runs the race detector. |
| File that changes between check and use (CWE-367) | gapdiff opens the path once and keeps the file open. Every later read is compared with a check from the first one. |
| Vulnerable or malicious dependency (CWE-1395) | `go.sum`, `go mod verify`, govulncheck, Dependabot with a 7-day delay, dependency review, and the check that no `net` function is linked. |
| Deserialisation of untrusted data (CWE-502) | gapdiff parses no format. It splits bytes on LF. |

## Evidence

| Check | Where it runs |
| --- | --- |
| Unit tests with the race detector on Linux, macOS and Windows | [ci.yml](../.github/workflows/ci.yml), job `test` |
| Exhaustive check of the protocol, and the planted defects | [ci.yml](../.github/workflows/ci.yml), job `protocol` |
| Fuzzing of the loader, the session and the screen | [ci.yml](../.github/workflows/ci.yml), job `fuzz` |
| Two copies of the real binary in pseudo-terminals, compared with `diff` | [ci.yml](../.github/workflows/ci.yml), job `drive` |
| golangci-lint with gosec, govulncheck, `go mod verify` | [ci.yml](../.github/workflows/ci.yml), job `lint` |
| CodeQL with the security and quality queries | [codeql.yml](../.github/workflows/codeql.yml) |
| Reproducible build on three hosts | [ci.yml](../.github/workflows/ci.yml), jobs `build` and `reproducible` |
| Workflow linting with actionlint and zizmor | [ci.yml](../.github/workflows/ci.yml), job `workflows` |
| OpenSSF Scorecard | [scorecard.yml](../.github/workflows/scorecard.yml) |
| Verification of every release before it is published | [release.yml](../.github/workflows/release.yml) |

## Security review

Gold asks for a security review that considers the security requirements and the security boundary. This is the record of the review of 2026-12-20, at commit `1e4a5d1`, the code of release 0.1.2.

**Who and how.** Claude, an AI model, did the review at the maintainer's request, in a session separate from the one that wrote this page. It read `main.go`, the four `internal` packages, the build and release scripts and workflows, and the verification steps in the README. It confirmed findings 1 to 4, 6 and 7 by running the built binary in a pseudo-terminal or the files of releases 0.1.0 and 0.1.2. Findings 5, 8 and 9 come from reading the code and the documentation. The maintainer read the findings before this record was merged.

**Result.** The review found no case where both people press the right keys and gapdiff reports different files as identical, or lists a wrong place. It found nine problems.

| # | Finding | Status |
| --- | --- | --- |
| 1 | "Same text, different format" does not say where the format differs. `text.Load` strips one CR from the end of every line. Two files that have a CR on different lines show the same lines and the same format facts, although their bytes differ. | Fixed. A mixed file lists its CRLF lines and a lone CR at the end is named, so the facts and the lines determine the bytes. |
| 2 | With `TEA_TRACE` set, Bubble Tea wrote a trace file that held the text on the screen. | Fixed. |
| 3 | The README's `sha256sum -c --ignore-missing` passed without output on macOS for an archive that `SHA256SUMS` does not list. | Fixed in the README. |
| 4 | The provenance check of one archive accepts an older release under a newer file name. | The README now tells the user to compare `gapdiff --version`. |
| 5 | The cosign commands and the first `gh` command match the repository by name, not by its numeric ID. | The README now says which checks rule out a later repository with the same name. |
| 6 | An option that gapdiff does not know was printed to stderr with its control characters. | Fixed. |
| 7 | A file of very many short lines needs about 28 times its size in memory, and each key press in the Rest round hashes the file again. | Fixed. gapdiff hashes each step once, draws only the rows on the screen, and keeps the file on disk. |
| 8 | `load` checked the path and then opened it again by name, so a pipe swapped in between could block the read. | Fixed. |
| 9 | The verification pins `build.yml`, but not the workflow that calls it or the event that started it. | Open. A change to that needs a commit on `main`, the same barrier as a change to `build.yml`. |

**Found sound.** The hash input of a fingerprint is unambiguous, and the four kinds of round are separated. The 36 bits do not overlap, and the word list has 2,048 different words. Every line outside a place is covered by a matching fingerprint. A file name and lines with ESC, OSC 52, C1 controls, bidirectional overrides and zero-width characters reached the screen, the window title and the printed result only as visible codes. A pipe, a device and a directory are refused. The signing job runs no code from the repository, every action is pinned, and `--signer-workflow` and `--source-ref` refuse other workflows and branches.

**Not covered.** Characters that a terminal draws wider than gapdiff measures, and runs where the two people press different keys.
