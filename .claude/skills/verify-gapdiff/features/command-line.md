# Command line

`gapdiff <file>` takes exactly one file. `--help` and `--version` print and exit. A wrong argument prints a one-line reason to stderr and exits non-zero without starting the screen.

## Sub-features

- `cli-help` prints the usage to stdout and exits 0 for `-h` and `--help`.
- `cli-version` prints `gapdiff <version>` and exits 0.
- `cli-arg-count` exits 2 with `gapdiff: give exactly one file` and the usage for zero or two arguments.
- `cli-unknown-flag` exits 2 and names the flag.
- `cli-missing-file` exits 1 with `gapdiff: "<path>": no such file`.
- `cli-directory` exits 1 with `gapdiff: "<path>" is a directory, give a file`.
- `cli-no-terminal` exits 1 with an error that mentions `TTY` when no terminal is available.

## How to get to it (user POV)

- Run `gapdiff` with the arguments below in a shell.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.
- `G=$W/bin/gapdiff` is set, and `mkdir -p $E/cli` has run.

- **Capture pattern.** Run each case as `$G <args> >$E/cli/<id>.out 2>$E/cli/<id>.err; echo $? >$E/cli/<id>.code`. The three files are the proof.
- **Help.** Run with `--help`, then with `-h`. Code `0`. Stdout starts with `Usage: gapdiff <file>`. Stderr is empty.
- **Version.** Run with `--version`. Code `0`. Stdout is one line starting with `gapdiff `.
- **No argument.** Run with no arguments. Code `2`. Stderr starts with `gapdiff: give exactly one file` and includes the usage. Stdout is empty.
- **Two arguments.** Run with `a b`. Code `2` and the same stderr.
- **Unknown flag.** Run with `--bogus`. Code `2`. Stderr contains `-bogus`.
- **Missing file.** Run with `/nonexistent`. Code `1`. Stderr is `gapdiff: "/nonexistent": no such file`.
- **Directory.** Run with `.`. Code `1`. Stderr is `gapdiff: "." is a directory, give a file`.
- **No terminal.** Run `$G $W/fixtures/base.conf </dev/null` from a shell with no controlling terminal, such as an agent's command tool. Code `1`. Stderr contains `TTY`.
- **Empty file.** Run `: > $W/fixtures/empty.conf` and `verify pair empty $W/fixtures/empty.conf $W/fixtures/base.conf`. It ends `done at step 8`. Side A prints `empty.conf: differs in 1 place` and `Before line 1, the other side has extra lines`. Side B prints `Lines 1 to 90`. In `$E/empty/transcript.txt` side A shows the same fingerprint for every `search` step, because an empty file has nothing more to hash.

## Gotchas

- `go run . <args>` reports exit code 1 for every failure. Always measure exit codes on the built binary.
- The version of a build from a modified tree ends in `+dirty`. Assert the `gapdiff ` prefix, not the whole line.
- The no-terminal case passes for the wrong reason inside an interactive terminal, where `/dev/tty` exists and the screen starts. Record whether the shell had a terminal.
- On an empty file the search question reads `The first lines, but this file is empty`. The harness must know that line, or `pair` times out at step 3.
