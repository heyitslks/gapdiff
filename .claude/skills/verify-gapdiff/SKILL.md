---
name: verify-gapdiff
description: Drive the real gapdiff program in pseudo-terminals and see what two people would see. gapdiff is a terminal program written in Blood that two people run on two machines to compare a file by a colour and three words. Use this after any change to gapdiff's screens, keys, file loading or command line, and whenever a claim that "it works" needs evidence from the running program instead of from its tests.
---

# Verify gapdiff

Two people each run `gapdiff <file>` on their own copy of a file. Every step both screens show three words on a block of colour. Both press `s` if colour and words match and `d` if not. After `q` the program prints its result.

The package `drive` plays both people. It starts the built program in pseudo-terminals, reads the screen through a terminal emulator, and presses only keys that a person has. It shares no code with gapdiff, so a mistake in gapdiff cannot hide in it.

Run every command from the repository root. Run Blood's commands one after the other, because two at once in the same folder cancel each other.

## Build

```sh
blood build app --release -o gapdiff
```

Build again after every change. `drive` runs the program you name and cannot know that it is old.

## Check everything

```sh
blood run drive -- check ./gapdiff
```

This takes about a minute and exits 1 if anything is wrong. It covers these things:

- The command line: options, exit codes, output and errors, for a missing file, a folder, a FIFO, a device, a file that is too large, and file names with control characters.
- 100 random pairs of files. The places that both sides print must be those of `diff`.
- Files that differ only in line endings.
- A file that changes while gapdiff runs.
- Quitting before the result: exit code 2, no output, and an empty terminal title.
- On Linux and macOS, `xargs gapdiff`, where the standard input is not the terminal.
- On Linux, a file from `/proc` and a file name that is not UTF-8. Elsewhere it says that these are not checked.

## Look at one case

```sh
blood run drive -- pair ./gapdiff a.txt b.txt          # both people, on an 80 by 24 terminal
blood run drive -- pair ./gapdiff a.txt b.txt 60 12    # the same on a smaller one
blood run drive -- keys ./gapdiff a.txt 80 24 d d '?'  # one person, and the screen after every key
```

`pair` prints one line for each step, with the round, the fingerprint on each side and the key that both pressed. Then it prints what each program printed and its exit code.

In `keys`, a printable key is itself. The other keys are `up`, `down`, `pgup`, `pgdown`, `home`, `end`, `enter`, `esc`, `backspace` and `ctrl+c`.

## What counts as evidence

- Name the command and quote its output. The tests of `core` are no evidence for the running program.
- Compare the result with something that is not gapdiff: `diff` for lines, `cmp` for "identical", `od -c` for line endings.
- Check both sides of a pair. A right answer on side A says nothing about side B.
- `drive` reads the colour from the cells of the terminal, and fails if the printed name is another one.

If `drive` stops with "no sign of", it prints the screen it saw. A healthy screen there usually means that a text on the screen changed. Change `drive/look.blood` with it.

`drive` stops the programs that it started. Never stop gapdiff by its name, because a person may be using it.
