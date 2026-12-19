# gapdiff

gapdiff tells two people whether a text file is the same on two machines that share no data channel, and where it differs. Each person runs gapdiff on their own machine. At every step, the two people compare a colour and three words across the two screens and press the same key. gapdiff is one static binary and never opens a network connection.

## The airgap problem

In an airgapped setup, one machine is on the internet and one is not. Each machine has its own screen, keyboard and mouse, and nothing can be copied between them. You still need to know whether a config file, a script or an export is the same on both sides. A checksum read aloud tells you whether the two files are the same. It does not tell you where they differ.

gapdiff asks a series of short questions about parts of the file. Each screen shows its answer as a colour and three words, and each comparison is one key press on each machine. At the end, each screen lists the line ranges that differ on its side.

## Compare a file

1. Each person runs gapdiff on their copy of the file:

	```sh
	gapdiff service.conf
	```

2. Read the three words on your screen to the other person. The colour behind them is a quick first check.
3. If both screens show the same colour and words, both press `s`. If they differ, both press `d`.
4. Repeat until both screens show the result.

The one rule is that both people press the same key at every step. The step number in the top right corner must be the same on both screens. If one person presses the wrong key, both press `u` to go back one step.

When gapdiff finds the first line that differs, it asks you to move to where the files agree again. Each person moves their own cursor with `j` and `k`. Read the lines to each other to find the place where the files continue the same way. When both screens show the same colour and words, both press `s`. Lines above your cursor that are marked `≠` are reported as different.

After a difference, the line numbers on the two screens can differ. Compare only the colour and the words.

### Keys

| Key | When | Action |
| --- | --- | --- |
| `s` | every step | The two screens match. |
| `d` | every step except realign | The two screens differ. |
| `u` | after step 1 | Undo the last step. |
| `j`, `k`, arrow keys | realign | Move the cursor one line. |
| `PgUp`, `PgDn` | realign | Move the cursor half a screen. |
| `g`, `Home` | realign | Move the cursor to the first line that differs. |
| `G`, `End` | realign | Move the cursor to the end of the file. |
| `n`, `p`, `j`, `k` | result | Select the next or the previous range that differs. |
| `?` | any time | Show or hide the help. |
| `q`, `Ctrl+C` | any time | Quit. |

## Results

- **Identical.** The two files are the same byte for byte.
- **Same text, different format.** Every line is the same, but the line endings (LF or CRLF), the byte order mark or the final newline differ. Each screen lists its own format facts, so you can compare them.
- **Different.** Each screen lists the line ranges that differ on its side. "After line 40, the other side has extra lines" means that the other file has lines at this place that this file does not have. Select a range with `n` and `p` to see its text.

When you quit, gapdiff prints the result to the terminal, so it stays in your scrollback.

gapdiff compares lines exactly. Trailing spaces and tabs count. The screen shows trailing spaces as `·` and tabs as `→`, and shows control characters and invalid UTF-8 as visible codes such as `^[` and `\x9B`.

## How many steps it takes

The first step compares the raw bytes. The second step compares all lines, ignoring line endings, the byte order mark and the final newline. If the lines differ, gapdiff asks whether the next 8, 16, 32 and more lines match, and then halves the range until it finds the first line that differs. After the two people realign, the search continues from the cursor.

One changed line takes 8 answers at line 1 and 28 answers at line 10,000 of a 10,000-line file. Four differences in a 90-line config file took 34 answers.

## Build

You need Go 1.27 or later.

```sh
CGO_ENABLED=0 go build -o gapdiff .
```

To build for another platform, set `GOOS` and `GOARCH`:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o gapdiff .
```

Use the same gapdiff version on both machines.

`scripts/check.sh` runs `gofmt`, `go vet` and the tests, builds the binary with `CGO_ENABLED=0`, and fails if the binary depends on Go's `net` package.

## Limits

- Each fingerprint is 36 bits of a SHA-256 digest. Two different inputs show the same colour and words with a probability of about 1 in 69 billion. That catches accidental changes. It does not stop an attacker who can edit the file and try many versions until one matches.
- gapdiff reads the whole file into memory.
- gapdiff compares one file per run.
- gapdiff splits lines on LF. A file that uses only CR as the line ending is one long line.
- Changes less than 3 lines apart can show as one range.
- If the two people realign at a wrong place where 3 lines happen to match, the ranges get larger than they need to be. The lines outside the ranges still match.
- The screen cuts long lines at its right edge. The fingerprint covers the whole line.

## License

gapdiff is licensed under the Apache License 2.0. See [LICENSE](LICENSE). The BIP 39 English word list in `internal/fingerprint` is under the MIT License. See [the word list notice](internal/fingerprint/bip39_english.NOTICE).
