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
- **A mature compiler.** gapdiff is written in [Blood](https://blood-lang.org/) 0.0.23, which its authors call early pre-alpha. The next section says what that means here.

## What gapdiff trusts Blood for

Blood's authors [state three things](https://github.com/anomalyco/blood/blob/v0.0.23/.github/SECURITY.md) that matter for gapdiff. Its ownership checker still accepts some unsafe programs. Its cryptography is not audited, and they advise against using it in production. Its Windows support is experimental.

| Trusted part | What could go wrong | What gapdiff does about it |
| --- | --- | --- |
| The ownership checker | A use after free that the compiler accepts | No code of gapdiff uses `std.Unsafe`. CI runs the tests of `core`, and then the whole program, with the address, thread and undefined-behaviour sanitizers of LLVM. The thread sanitizer runs only the tests in which gapdiff itself uses several threads. |
| SHA-256 in `std.crypto` | A wrong digest, so that two people see different words for the same lines, or the same words for different ones | The tests compute the digests that the standard, FIPS 180-4, publishes. They also require 301 fingerprints that gapdiff 0.3.0 showed, which used the SHA-256 of Go. The digest protects no secret, so timing attacks do not matter. |
| The compiler and the runtime | A miscompiled program | `drive` checks each release binary from the outside, on the platform it is for, and compares its results with `diff`. |

Blood 0.0.21 and 0.0.22 [miscompiled some nested loops](https://github.com/anomalyco/blood/pull/4872). gapdiff 0.4.0 and 0.4.1 were built with them. The compiler marks each loop that it rewrote in this way, and the code of the two releases has no such mark on any platform.

None of this proves that Blood is free of errors. If you need a tool on a mature toolchain, use release 0.3.0, which is written in Go. It shows the same colours and words.

## Threat model

| Who | What they can do | What they want |
| --- | --- | --- |
| The author of a file | Choose every byte of the file and its name, on one machine or on both | Crash or hang gapdiff, draw a false screen through terminal control sequences, or make a changed file pass as identical |
| An attacker on the network or on a mirror | Change an archive, `SHA256SUMS`, or a signature file on its way to the user | Get the user to run a changed binary |
| An attacker in the supply chain | Publish a bad version of Blood or of a GitHub Action, or open a pull request | Get code into a signed release |

The two people, their keyboards, their voices, and their machines are trusted.

## Trust boundaries

| Boundary | What crosses it | What guards it |
| --- | --- | --- |
| File to program | The bytes of the file and the file name from the command line | `open` in `app/file.blood` accepts only a regular file. `core/document.blood` accepts any bytes, and every byte sequence has a defined meaning as lines. |
| Program to terminal | The file's lines, the file name, the result | `visible` in `core/visible.blood`. It passes printable characters and replaces everything else with a visible code. |
| Keyboard to program | Key presses | `key_name` in `app/terminal.blood` and the table in `core/command.blood` name the keys that do something. Every other key is ignored. |
| Person to person | A colour, three words, a step number | Nothing technical. This is the channel that gapdiff exists to keep small. |
| Source to release | The tagged commit, Blood and its packages, clang and musl | The branch ruleset, pinned actions, the checksum of Blood in `.github/actions/blood`, `package.lock`, the reproducible build, and the isolated signing job in `build.yml` |
| Release to user | The archives and their signature files | The verification steps in the README |

## Why each requirement holds

### A true answer

- A comparison is a deterministic function of the file and the answers. Two honest people are therefore always in the same round.
- A fingerprint input names its kind of round and ends each line with an LF, which no line contains, so two different sequences of lines never give the same hash input. What remains is a chance collision in 36 bits, about 1 in 69 billion per step.
- The first step compares all bytes, so "identical" is reported only after a fingerprint of the whole file matched.
- Blood's model checker runs the real protocol, `Round.next`, for every pair of files of up to 8 lines that are made of two different lines, for every pair of up to 3 lines that can also differ in their format, for every single edit in files of up to 100 lines, and for every two edits in files of up to 18 lines, with every choice that two honest people have. It requires the right verdict, that every search ends at the first line that differs, that no differing line is outside a place, and that every run ends.
- The same check finds each of seven mistakes that the tests plant in the protocol, which shows that it can fail.
- The model checker compares lines and not fingerprints. Another test drives two real screens over real files, with real fingerprints, and requires the same answer as the ideal protocol at every step.
- Property tests compare the lines and the fingerprints of random files with a plain and slow way to compute them, on one core and on all of them, for files that cross the borders of chunks and leaves.
- `drive` compares the results of the built program on random pairs of files with those of `diff`.
- gapdiff reads parts of the file again at later steps. `load` in `core/document.blood` compares the SHA-256 digest of each part with the first read, so a file that changes while gapdiff runs ends in an error and not in a fingerprint of mixed contents. A test changes and cuts a file at random steps.

### A file cannot take over the program or the terminal

- Blood checks every index and every calculation with integers at run time, also in a release build, so an index out of bounds or an overflow stops the program. Values have no null. gapdiff's own code uses no unsafe operation. The gaps of the ownership checker are the exception, see [What gapdiff trusts Blood for](#what-gapdiff-trusts-blood-for).
- Property tests feed arbitrary files, file names, keys and terminal sizes to the document and the screen. ClusterFuzzLite fuzzes the screen with the same kinds of input, for two minutes on every change and for ten minutes every week. After every key, `fuzz/screen.blood` requires that the rows fit the terminal, and that the rows, the window title and the result hold no control character.
- Every line and the file name pass through `visible` before they reach the terminal. The result that gapdiff prints on exit takes the file name through `visible` as well. A test compares what `visible` hides with the tables of the Unicode standard, for every character.
- `Screen` in `core/screen.blood` holds the file name and the document in private fields, and the compiler refuses code in `app` that reads them. `app` draws only the rows and the title that `Screen` returns.
- `open` in `app/file.blood` opens the path once, without waiting, and checks the open file. It reads only a regular file, so a read cannot block on a pipe or a device.
- An option that gapdiff does not know is printed through `visible` as well, so a file name that starts with `-` cannot write to the terminal either.
- One thread owns the state of the comparison. Threads that hash and search the file return values. The compiler refuses a parallel function that changes what it shares, and CI runs these tests with the thread sanitizer.

### No side effects

- The compiler refuses a Blood package that reaches for a part of the machine that its `caps` do not name. `core` names nothing. `app` names the environment, files, threads and the standard streams, and neither the network nor other programs.
- `caps` do not limit the services that a caller passes in. A function that uses one names it after `needs`. The code of `core` needs only `document.Source`, which reads the file, and `std.tasks.Tasks`, which shares work between threads. `app` has no access to the network or to other programs, so it cannot pass them in.
- The capability for files covers writing as well. `app` calls it only in `app/file.blood`, to open a file for reading and to read it.
- Blood's terminal packages call C functions, which the compiler does not check. For macOS, the release build also lists the system functions that the binary calls, and fails if one of them opens a connection, starts a program, or creates, renames or removes a file. The binaries for Linux are static and have no such list.
- gapdiff reads environment variables only to find out what the terminal can do.

### A release that verifies came from this repository

- The branch ruleset lets a change reach `main` only through a pull request, with a signed commit and a CodeQL scan that reports no error. The maintainer merges a pull request only when every CI job has passed.
- Every GitHub Action is pinned to a commit. Dependabot proposes updates only after a version is 7 days old, and the dependency review workflow checks each update.
- The two actions of ClusterFuzzLite are pinned as well, but they start images by a tag that can move. They run in a job that can only read the repository, and no release uses what they build.
- Blood is pinned to a version and a SHA-256 checksum. gapdiff uses no package from outside of Blood's own distribution.
- The release build runs in a reusable workflow with no cache, apart from the job that signs. The signature is a Sigstore signature bound to that workflow in this repository on `main`. No long-lived signing key exists.
- The builds are reproducible, so anyone with the same versions of Blood and clang can rebuild a tag and compare the binaries.
- The release workflow verifies the uploaded files the way a user would, online and offline, before it publishes.

## Secure design principles

These are the principles of Saltzer and Schroeder.

| Principle | How gapdiff applies it |
| --- | --- |
| Economy of mechanism | About 1,500 lines of code in the binary's own packages, without comments, the word list and the license texts. No configuration, no plugins, no network, one input file. |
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
| Memory corruption: out-of-bounds read or write, use after free, null dereference (CWE-787, CWE-125, CWE-416, CWE-476) | Blood checks indexes, has no null, and tracks ownership. gapdiff's own code has no unsafe operation. The ownership checker has known gaps, and the sanitizers in CI look for what it misses. |
| Injection into the terminal (CWE-150, CWE-74) | `visible` encodes all output that comes from the file. |
| Command, SQL or code injection (CWE-78, CWE-89, CWE-94) | gapdiff starts no process, has no database, and evaluates nothing. |
| Path traversal and unintended file access (CWE-22) | gapdiff opens only the path that the user typed, for reading. |
| Uncontrolled resource consumption (CWE-400) | gapdiff keeps the file on disk and needs less than 20 MB of memory for most files. Only a regular file is accepted. The screen reads only the start of a long line and the blanks at its end. gapdiff refuses a file larger than 16 GB, and reads no more than the size the file had when gapdiff opened it. A file whose size is 0 when gapdiff opens it, such as one in `/proc`, is read into memory, and gapdiff refuses it if it holds more than 1 GB. A file that switches between LF and CRLF on every line needs up to 15 times its size in memory, so a file below the limit can still need more memory than the machine has. The Limits section states this. |
| Integer overflow (CWE-190) | Line counts and offsets have 64 bits and are bounded by the largest file that gapdiff accepts, 16 GB. An overflow stops the program. |
| Missing or broken authentication, authorisation, and secrets handling (CWE-287, CWE-862, CWE-798) | gapdiff has no users, no privileges and no secrets. |
| Weak cryptography (CWE-327, CWE-328) | SHA-256. The cut to 36 bits is a stated limit, not a hidden one. Blood's implementation is not audited, and the tests compare it with published digests. |
| Race condition (CWE-362) | One thread owns the state of the comparison, and the others can only read what they share. CI runs the thread sanitizer. |
| File that changes between check and use (CWE-367) | gapdiff opens the path once and keeps the file open. Every later read is compared with a check from the first one. |
| Vulnerable or malicious dependency (CWE-1395) | No packages from outside of Blood's distribution, which is pinned by checksum. Dependabot with a 7-day delay and dependency review for the actions. No service reports vulnerabilities in Blood, so the maintainer follows its releases. |
| Deserialisation of untrusted data (CWE-502) | gapdiff parses no format. It splits bytes on LF. |

## Evidence

| Check | Where it runs |
| --- | --- |
| Model checks, property tests and unit tests on Linux x86-64, Linux ARM64, macOS and Windows | [ci.yml](../.github/workflows/ci.yml), job `test` |
| The tests of `core` and the whole program with the address, thread and undefined-behaviour sanitizers | [ci.yml](../.github/workflows/ci.yml), job `sanitizers` |
| Mistakes planted in the source of `core`, each with the test that must notice it | [ci.yml](../.github/workflows/ci.yml), job `mistakes` |
| Fuzzing of the screen with the address sanitizer | [fuzz.yml](../.github/workflows/fuzz.yml) |
| Two copies of each release binary in pseudo-terminals, compared with `diff` | [binaries.yml](../.github/workflows/binaries.yml) |
| Types, ownership, effects and lints of Blood | [ci.yml](../.github/workflows/ci.yml), job `check` |
| Reproducible builds for every platform, each on two machines | [ci.yml](../.github/workflows/ci.yml), job `reproducible` |
| CodeQL for the workflows. It does not know Blood. | [codeql.yml](../.github/workflows/codeql.yml) |
| Workflow linting with actionlint and zizmor | [ci.yml](../.github/workflows/ci.yml), job `workflows` |
| OpenSSF Scorecard | [scorecard.yml](../.github/workflows/scorecard.yml) |
| Verification of every release before it is published | [release.yml](../.github/workflows/release.yml) |

## Security review

This is the record of the security review of 2026-12-20, at commit `1e4a5d1`, the code of release 0.1.2.

That code was written in Go. The version in Blood keeps the protocol, the format of the fingerprints and the rules for what reaches the terminal, but it is new code, and nobody has reviewed it in this way yet. The names of files and tools in this record are those of the Go version.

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
