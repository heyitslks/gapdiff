# Architecture

gapdiff is one program, written in [Blood](https://blood-lang.org/). It reads one file, asks one person a series of questions on a terminal, and prints a result. Two people run it on two machines, and the only link between the two runs is what the people say to each other.

## The parts

The repository is a Blood workspace with five packages. Only `core` and `app` are in the binary.

| Package | What it does | What it may use |
| --- | --- | --- |
| `core` | Decides everything: the rounds, the fingerprints, the lines of the file, and what each screen shows. | Nothing of the machine by itself. `caps` in `core/package.blood` is empty. Its caller passes in a way to read the file and to share work between threads. |
| `app` | The program. It reads the command line, opens the file, runs the terminal, and prints the result. | The environment, files, threads and the standard streams. It calls C only through Blood's terminal packages. |
| `drive` | Starts two copies of the real binary in pseudo-terminals, plays both people, and compares the result with `diff`. It shares no code with `core` or `app`. | Not in the binary. |
| `fuzz` | Runs the screen on the inputs of a fuzzer, and stops at one that breaks a rule. `.clusterfuzzlite` builds it. | Not in the binary. |
| `tools` | The commands of this repository, such as the release build and the check of the license texts. `blood run tools` lists them. | Not in the binary. |

The compiler refuses a package that reaches for a part of the machine that its `caps` do not name. It does not limit the services that a caller passes in. A function that uses such a service names it after `needs`, so a review can see it. [Effects](#effects) names the two that `core` uses.

These are the parts of `core`:

| Namespace | What it does |
| --- | --- |
| `protocol` | The comparison protocol as a pure function, `Round.next`. `Comparison` adds the places found so far and the history for undo. |
| `document` | Reads the file, splits its bytes into lines, and checks at every later read that the file has not changed. It leaves out a UTF-8 byte order mark and one CR at the end of each line, and records these format facts. |
| `fingerprint` | Turns the file or a range of its lines into one of 8 colours and 3 of 2048 words. These are 36 bits of a SHA-256 digest. |
| `screen` | Holds one side of a comparison, turns the name of a key into a change, and returns the rows of the screen as values. It also makes every byte of the file visible before it reaches a row. |

### Effects

`core` cannot read a file, but it has to. It names what it needs as a service, `document.Source`, with one operation: read some bytes at an offset. A function that reads the file says so in its signature with `needs { document.Source }`, and one that can fail says `fails { document.Fault }`.

`app` provides the service from an open file. The tests provide it from memory, from a file that changes between two reads, and from one that fails. The code under test is the same in all cases.

Threads work the same way. A function that shares work between cores says `needs { std.tasks.Tasks }`, and a test can run it on one core.

## The comparison protocol

A comparison is a state machine. Its state depends on its own file and on the answers it was given, and on nothing else. Two sides that get the same answers are therefore in the same round at the same step, each over its own file.

Each round shows a fingerprint. Both people answer `s` if the two fingerprints are the same and `d` if they differ.

| Round | The fingerprint covers | On `s` | On `d` |
| --- | --- | --- | --- |
| `Bytes` | The whole file, byte for byte | Done: identical | Rest |
| `Rest` | Every line from the anchor to the end of the file | Done | Search |
| `Search` | The next 8, 16, 32 and more lines after the anchor, then half of the remaining range each time | The first difference is after this range | The first difference is inside this range |
| `Realign` | The 3 lines at this side's cursor | The files agree again from here. Record the place, then Rest from the cursor | Not offered. The people move their cursors instead |
| `Done` | Nothing. The screen shows the result | | |

The search ends at the first line that differs. The comparison then enters `Realign`. Each person moves a cursor on their own side until both screens show the same fingerprint. A person can also type the three words on the other screen, and `find` moves the cursor to the first place on this side that shows them. Like any cursor move, that is not a step. The lines between the first differing line and the cursor become one place that differs. The anchor moves to the cursor, and the comparison continues with `Rest`.

Undo restores the round and the number of places from before the last answer.

### What a fingerprint hashes

A fingerprint is the first 36 bits of a SHA-256 digest, the root. The input of the root is the name of the kind of round, a flag in some rounds, and then the SHA-256 digests of the leaves, in order. A leaf is a piece of what the round covers. All leaves of a long file can be hashed at the same time.

| Round | Name | Flag | A leaf is |
| --- | --- | --- | --- |
| `Bytes` | `gapdiff bytes` | None | 256 KiB of the file, as it is on disk |
| `Rest` | `gapdiff rest` | None | 1,024 lines |
| `Search` | `gapdiff prefix` | Whether the round asks about more lines than the file has | 1,024 lines |
| `Realign` | `gapdiff window` | Whether the window has fewer than 3 lines | 1 line |

- The last leaf is shorter if the round covers no whole number of leaves. A round that covers nothing has no leaf.
- Lines are counted from the anchor, not from the start of the file. The two sides can have a different number of lines before the anchor, and their leaves must still hold the same lines.
- A line goes into a leaf without its line break and without one CR before that, and is followed by one LF. A line holds no LF, so the lines `ab`, `c` and the lines `a`, `bc` give different leaves.
- The name goes in as its length in 8 bytes, the highest first, and then its bytes. It makes the same lines give different fingerprints in a search and in a realign. The flag is one byte, 0 or 1.
- The first 3 bits of the root choose the colour, and the next three groups of 11 bits choose the words.

A `Rest` round and all search steps after it have the same anchor, so `Leaves` in `core/fingerprint.blood` keeps the digests. A search step hashes at most one leaf, the shorter one at its end.

The format has no version in it. A change to it changes the colours and words, so it is a breaking change. The format is still the one of gapdiff 0.3.0, the last release written in Go. `core/recorded_tests.blood` holds fingerprints that 0.3.0 showed, and requires the same ones.

### How the file is read

`Document.open` reads the file once, in chunks of 256 KiB and on every core. For each chunk it keeps the SHA-256 digest that the `Bytes` round needs and the number of LFs before the chunk. The file itself stays on disk.

Every later read goes through one function, `load` in `core/document.blood`. It reads a whole chunk again and compares its SHA-256 digest with the first one before any byte of the chunk is used.

If the digest differs, if the chunk is shorter than before, or if the read fails, the screen has an error from then on. It shows the error in place of a fingerprint, takes no key but `q` and `Ctrl+C`, and gapdiff exits 2.

## Properties the design depends on

- **No shared state between the two machines.** Nothing synchronises the two runs except the people. The step number on the screen is how they notice that they are out of step.
- **Deterministic.** The same file and the same keys give the same screens on every platform and on any number of cores. gapdiff reads no configuration.
- **No network and no writes.** `app` does not ask for the capability to open a connection or to start a program. It can open files, because it must read one, and the only call that does so opens for reading.
- **The file is not in memory.** gapdiff accepts only a regular file, opens it once, and keeps it open until it exits. The exception is a file that says it has 0 bytes, such as one in `/proc`. gapdiff reads that one to its end and keeps it in memory, and refuses it if it holds more than 1 GB.
- **One thread owns the state.** Other threads only hash or search parts of the file. The call that starts them waits for them to end, and none of them runs between two key presses.
- **The screen cannot be driven by the file.** `visible` in `core/visible.blood` replaces control characters, invalid UTF-8, format characters and line or paragraph separators with visible codes.

## How the design is tested

`core` is made of values and pure functions so that Blood's tools can run it as it is, without a copy or a model of it that could be wrong.

| Tool | What it does here |
| --- | --- |
| Model checker | Walks every state that two honest people can reach with every pair of small files, and requires a true result, places that pair up, and an end. It also walks everything that one person can press, honest or not. |
| Planted mistakes in the model | Runs the same walk on a protocol with a mistake in it, and requires that the right property breaks. |
| Refinement | Drives two real screens over two real files, and requires that they do what the ideal protocol does at every step. The ideal protocol compares lines, not fingerprints. |
| Property tests | Make random files, reads, keys and terminal sizes, and compare the result with a plain and slow way to compute it. A failure is reduced to a small case. |
| Fuzzing | Changes files, names, keys and terminal sizes to reach code that no input reached before, and checks everything that the screen would show. |
| Refinement types and contracts | `Word` is a number below 2,048, and `narrow` requires a range that is not empty. |
| Capabilities and effects | Say in every signature what a function may touch, and let the tests replace it. |

`blood run tools -- mistakes` plants mistakes in the source of `core`, one at a time. Each mistake names the test that must notice it, and that test must fail. `drive` then checks the built program from the outside.

## Build and release

`blood run tools -- build` builds the binary for one platform and fixes every setting that changes the bytes. The Linux binaries are static and link musl. The macOS binary needs only the system library. The Windows binary needs the Visual C++ Redistributable. Blood links the binaries for macOS and Windows only on those systems. `blood run tools -- pack` makes the four archives and `SHA256SUMS`, and gives the same bytes for the same binaries.

A release starts when the maintainer merges the release pull request. [release.yml](../.github/workflows/release.yml) tags the commit and calls [build.yml](../.github/workflows/build.yml), which builds the archives, attests their provenance, and signs `SHA256SUMS` with Sigstore. The workflow then downloads the release and verifies it with `blood run tools -- verify` before it publishes.

[ASSURANCE.md](ASSURANCE.md) argues why this design meets the security requirements.
