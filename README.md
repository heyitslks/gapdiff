# gapdiff

<p align="center">
	<a href="https://scorecard.dev/viewer/?uri=github.com/heyitslks/gapdiff"><img alt="OpenSSF Scorecard" src="https://img.shields.io/ossf-scorecard/github.com/heyitslks/gapdiff?label=OpenSSF%20Scorecard&style=for-the-badge"></a>
	<a href="#verify-a-release"><img alt="SLSA Build Level 3" src="https://img.shields.io/badge/SLSA-Level%203-blue?style=for-the-badge"></a>
</p>

<p align="center">
	<a href="https://www.bestpractices.dev/projects/18379"><img alt="OpenSSF Best Practices" src="https://www.bestpractices.dev/projects/18379/badge"></a>
</p>

<p align="center">
	<a href="https://github.com/heyitslks/gapdiff/actions/workflows/ci.yml?query=branch%3Amain"><img alt="Build" src="https://img.shields.io/github/actions/workflow/status/heyitslks/gapdiff/ci.yml?branch=main&label=Build"></a>
	<a href="https://github.com/heyitslks/gapdiff/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/heyitslks/gapdiff"></a>
	<a href="https://github.com/heyitslks/gapdiff/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/heyitslks/gapdiff/total?label=Downloads"></a>
	<a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/heyitslks/gapdiff"></a>
</p>

gapdiff tells two people whether a text file is the same on two machines that share no data channel, and where it differs. Each person runs gapdiff on their own machine. At every step, the two people compare a colour and three words across the two screens and press the same key. gapdiff is one binary and never opens a network connection.

<p align="center">
	<img alt="Two terminals side by side, an online host and an airgapped host. Each runs gapdiff on its copy of a Helm values file. After 15 answers, both screens list lines 9 and 16 as different." src="docs/demo.gif">
</p>

## The airgap problem

In an airgapped setup, one machine is on the internet and one is not. Each machine has its own screen, keyboard and mouse, and nothing can be copied between them. You still need to know whether a config file, a script or an export is the same on both sides. A checksum read aloud tells you whether the two files are the same. It does not tell you where they differ.

gapdiff asks a series of short questions about parts of the file. Each screen shows its answer as a colour and three words, and each comparison is one key press on each machine. At the end, each screen lists the line ranges that differ on its side.

## Compare a file

1. Each person runs gapdiff on their copy of the file:

	```sh
	gapdiff service.conf
	```

2. Read the colour's name and the three words on your screen to the other person. The colour behind them is a quick first check. A terminal with few colours can draw another shade, so the name decides.
3. If both screens show the same colour name and words, both press `s`. If they differ, both press `d`.
4. Repeat until both screens show the result.

The one rule is that both people press the same key at every step. The step number in the top right corner must be the same on both screens. If one person presses the wrong key, both press `u` to go back one step. Until the result is shown, `s` and `d` each count as one step in every round, so the step numbers stay the same and one `u` on each side undoes the two keys.

gapdiff needs a terminal of at least 60 columns and 12 rows. That size shows the step number, the colour's name, the three words and every format fact in full. On a smaller terminal gapdiff says so and takes no answer.

When gapdiff finds the first line that differs, it asks you to move to where the files agree again. Each person moves their own cursor with `j` and `k`. Read the lines to each other to find the place where the files continue the same way. When both screens show the same colour and words, both press `s`.

In a file with many changes, let gapdiff find the place on one side. One person moves the cursor to a line that is probably the same in both files and appears only once, and reads the three words out. The other person presses `/`, types the words and presses `Enter`. The cursor goes to the first place that shows them. If the file has no such place, gapdiff says so, and the first person tries another line. Only the person who types uses `/`. It is not a step, so the step numbers stay the same.

Lines above your cursor that are marked `≠` are reported as different.

After a difference, the line numbers on the two screens can differ. Compare only the colour and the words.

### Keys

| Key | When | Action |
| --- | --- | --- |
| `s` | every step | The two screens match. |
| `d` | every step except realign | The two screens differ. |
| `u` | after step 1 | Undo the last step. |
| `j`, `k`, `n`, `p`, arrow keys | realign | Move the cursor one line. |
| `PgUp`, `PgDn` | realign | Move the cursor half a screen. |
| `g`, `Home` | realign | Move the cursor to the first line that differs. |
| `G`, `End` | realign | Move the cursor to the end of the file. |
| `/` | realign | Type the three words on the other screen, then `Enter`, to move the cursor to them. `Esc` cancels. |
| `n`, `p`, `j`, `k`, arrow keys | result | Select the next or the previous range that differs. |
| `PgUp`, `PgDn` | result | Move the selection by half a screen of ranges. |
| `g`, `Home`, `G`, `End` | result | Select the first or the last range that differs. |
| `?` | any time, except while you type words | Show or hide the help. |
| `q` | any time, except while you type words | Quit. |
| `Ctrl+C` | any time | Quit. |

## Results

- **Identical.** The two files are the same byte for byte.
- **Same text, different format.** Every line is the same, but the line endings (LF or CRLF), the byte order mark or the final newline differ. Each screen lists its own format facts, so you can compare them. The facts and the lines together determine the bytes of the file, so at least one fact differs. A file that mixes LF and CRLF lists the lines that end in CRLF, and a last line that ends in a CR without an LF is named. The screen lists the first three runs of CRLF lines, and the result printed when you quit lists all of them.
- **Different.** Each screen lists the line ranges that differ on its side. "After line 40, the other side has extra lines" means that the other file has lines at this place that this file does not have. Select a range with `n` and `p` to see its text.

When you quit, gapdiff prints the result to the terminal, so it stays in your scrollback.

The exit status tells a script the result. It follows `diff` and `cmp`:

| Exit status | Meaning |
| --- | --- |
| 0 | The two files are identical. |
| 1 | The two files differ, in their lines or only in their format. |
| 2 | There is no result. gapdiff could not read the file or start the screen, the file changed while gapdiff ran, the arguments were wrong, or you quit before the result. |

`--help`, `--version` and `--licenses` exit 0.

If `SIGTERM`, `SIGINT` or `SIGHUP` ends gapdiff, it restores the terminal, and a shell reports 128 plus the number of the signal, such as 143 for `SIGTERM`.

gapdiff compares lines exactly. Trailing spaces and tabs count. The screen shows trailing spaces as `·` and tabs as `→`, and shows control characters and invalid UTF-8 as visible codes such as `^[` and `\x9B`. Characters that draw nothing or look like a space, such as a no-break space or a variation selector, show as their code point, such as `<U+00A0>`.

## How many steps it takes

The first step compares the raw bytes. The second step compares all lines, ignoring line endings, the byte order mark and the final newline. If the lines differ, gapdiff asks whether the next 8, 16, 32 and more lines match, and then halves the range until it finds the first line that differs. After the two people realign, the search continues from the cursor.

One changed line takes 8 answers at line 1 and 28 answers at line 10,000 of a 10,000-line file. Four differences in a 90-line config file took 34 answers.

## Install

Download the archive for your platform from the [releases page](https://github.com/heyitslks/gapdiff/releases), verify it as described below, and unpack it. Each archive holds the binary, this README, the license, the word list notice and `THIRD_PARTY_NOTICES`, the licenses of the code from other projects in the binary.

| Platform | Archive | Needs |
| --- | --- | --- |
| Linux, x86-64 | `gapdiff_<version>_linux_amd64.tar.gz` | Nothing else. The binary is static. |
| Linux, ARM64 | `gapdiff_<version>_linux_arm64.tar.gz` | Nothing else. The binary is static. |
| macOS, Apple silicon | `gapdiff_<version>_darwin_arm64.tar.gz` | macOS 13 or later. |
| Windows, x86-64 (experimental) | `gapdiff_<version>_windows_amd64.zip` | The [Microsoft Visual C++ Redistributable](https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist). |

Windows support is experimental, because it is experimental in [Blood](https://blood-lang.org/), the language that gapdiff is written in. Release 0.3.0 is the last one for macOS on Intel and for Windows on ARM64.

Use the same gapdiff version on both machines. Two versions can show different colours and words for the same file. `gapdiff --version` prints the version.

To uninstall gapdiff, delete the binary. gapdiff creates no other file.

## Verify a release

GitHub Actions builds every release from its tag, in [build.yml](.github/workflows/build.yml), and signs what it builds with [Sigstore](https://www.sigstore.dev/). A signature names the workflow that made it and is recorded in Sigstore's public transparency log. There is no long-lived signing key that could leak. Each release has these files next to the archives:

| File | What it is |
| --- | --- |
| `SHA256SUMS` | The SHA-256 of every archive. |
| `SHA256SUMS.sigstore.json` | A cosign signature of `SHA256SUMS`. |
| `gapdiff_<version>_provenance.sigstore.json` | [SLSA](https://slsa.dev/) build provenance for every archive, `SHA256SUMS` and the SBOM. It records the repository, the commit, the workflow and the runner. |
| `gapdiff_<version>_sbom.spdx.json` | The SBOM: the Blood packages and the other code and data in the binaries, in SPDX. |
| `gapdiff_<version>_sbom.sigstore.json` | An attestation that the SBOM describes every archive. |

The build runs in a reusable workflow, apart from the workflow that starts it and from the job that signs. GitHub documents this setup as meeting [SLSA v1.0 Build Level 3](https://docs.github.com/en/actions/concepts/security/artifact-attestations). A valid signature proves that a file came out of `build.yml` in `heyitslks/gapdiff`, run on a GitHub-hosted runner for a push to `main`. It says nothing about bugs in the code.

The examples use version 0.1.3 on Linux. Change the file names for your version and platform.

A provenance check of one archive proves which workflow built it, not which version it is. An older release, renamed to the file names of a newer one, passes the check. After you unpack the archive, run `gapdiff --version` and check that it prints the version you meant to install, such as `gapdiff v0.1.3`.

### With network

With the [GitHub CLI](https://cli.github.com/), logged in with `gh auth login`:

```sh
gh attestation verify gapdiff_0.1.3_linux_amd64.tar.gz \
  --repo heyitslks/gapdiff \
  --signer-workflow heyitslks/gapdiff/.github/workflows/build.yml \
  --source-ref refs/heads/main \
  --deny-self-hosted-runners
```

It prints `Verification succeeded!` and exits 0 only if GitHub holds a provenance attestation for exactly this file, signed by that workflow.

### On an airgapped machine

On a machine with network, download the archive and `gapdiff_0.1.3_provenance.sigstore.json`, and write the current Sigstore keys to a file:

```sh
gh attestation trusted-root > trusted_root.jsonl
```

`trusted_root.jsonl` holds the keys of Sigstore's public instance and of GitHub's instance, fetched and checked through their [TUF](https://theupdateframework.io/) repositories. It is what the offline check trusts, so take it only from `gh attestation trusted-root`, never from the release or from anyone who could change the release. Sigstore rotates its keys a few times a year, so write a fresh one each time you bring a new release across.

Copy the three files and `gh`, which is one binary, to the airgapped machine. There, with no login:

```sh
gh attestation verify gapdiff_0.1.3_linux_amd64.tar.gz \
  --bundle gapdiff_0.1.3_provenance.sigstore.json \
  --custom-trusted-root trusted_root.jsonl \
  --repo heyitslks/gapdiff \
  --signer-workflow heyitslks/gapdiff/.github/workflows/build.yml \
  --source-ref refs/heads/main \
  --deny-self-hosted-runners
```

A bundle names the repository by the name it had when it was signed. To rule out a later repository with the same name, check the repository's numeric ID too. This prints `1502344089`:

```sh
gh attestation verify gapdiff_0.1.3_linux_amd64.tar.gz \
  --bundle gapdiff_0.1.3_provenance.sigstore.json \
  --custom-trusted-root trusted_root.jsonl \
  --repo heyitslks/gapdiff \
  --signer-workflow heyitslks/gapdiff/.github/workflows/build.yml \
  --format json --jq '.[].verificationResult.signature.certificate.sourceRepositoryIdentifier'
```

### With cosign

[cosign](https://github.com/sigstore/cosign) v3 checks the signature of `SHA256SUMS`, and `SHA256SUMS` then checks the archive:

```sh
cosign verify-blob SHA256SUMS \
  --bundle SHA256SUMS.sigstore.json \
  --certificate-identity https://github.com/heyitslks/gapdiff/.github/workflows/build.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
grep -qxF "$(sha256sum gapdiff_0.1.3_linux_amd64.tar.gz)" SHA256SUMS && echo OK
```

The last command prints `OK` only if `SHA256SUMS` lists the archive under its file name with its checksum. It prints nothing if the archive differs, or if `SHA256SUMS` does not list it.

cosign can check the provenance of one archive as well:

```sh
cosign verify-blob-attestation gapdiff_0.1.3_linux_amd64.tar.gz \
  --bundle gapdiff_0.1.3_provenance.sigstore.json \
  --new-bundle-format \
  --type https://slsa.dev/provenance/v1 \
  --certificate-identity https://github.com/heyitslks/gapdiff/.github/workflows/build.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Offline, add `--trusted-root sigstore_root.json` to both cosign commands. cosign takes one root, the line of `trusted_root.jsonl` for Sigstore's public instance:

```sh
grep -F '"https://fulcio.sigstore.dev"' trusted_root.jsonl > sigstore_root.json
```

On macOS, use `shasum -a 256` for `sha256sum`. On Windows, compare the output of `Get-FileHash gapdiff_0.1.3_windows_amd64.zip` in PowerShell with the line for that file in `SHA256SUMS`.

cosign matches the repository by its name only, and so does the `gh` command under [With network](#with-network). Only the `gh` commands that check [the numeric repository ID](#on-an-airgapped-machine), or `blood run tools -- verify`, rule out a later repository with the same name.

### Every file at once

In a checkout of this repository, one command runs all of the checks above on a folder that holds a whole release. It needs Blood, `gh` and cosign. The release workflow runs it on the uploaded files, online and offline, before it publishes a release.

```sh
blood run tools -- verify 0.4.0 ~/Downloads/gapdiff-0.4.0                      # online
blood run tools -- verify 0.4.0 ~/Downloads/gapdiff-0.4.0 trusted_root.jsonl   # offline
```

It expects the four archives of a release after 0.3.0. For an older release, use the script in that release's tag.

### Rebuild a release

The binaries for Linux and macOS are reproducible. The same tag, built with the same Blood and the same clang, gives the same bytes in any folder. CI builds each of them twice, on two machines, on every change. The release builds run on GitHub's `ubuntu-24.04`, `ubuntu-24.04-arm` and `macos-15` runners. To rebuild the Linux binary, use Ubuntu 24.04 with `clang-18`, `lld-18` and `musl-dev`:

```sh
git clone https://github.com/heyitslks/gapdiff
cd gapdiff
git checkout v0.4.0
blood run tools -- build linux_amd64 /tmp/gapdiff-0.4.0
cmp /tmp/gapdiff-0.4.0/gapdiff ~/Downloads/gapdiff_0.4.0_linux_amd64/gapdiff
```

## Build

You need [Blood](https://blood-lang.org/) 0.0.19, the version that `workspace.blood` names. On Linux, you also need clang and lld.

```sh
blood build app --release -o gapdiff
```

This binary is for machines like yours. A release binary also runs on older ones. `blood run tools -- build <platform> <folder>` builds with the settings of a release, for `linux_amd64`, `linux_arm64`, `darwin_arm64` or `windows_amd64`:

- The Linux builds need `musl-dev`, and a Linux machine with the same processor type.
- The macOS build needs a Mac.
- For Windows, the command writes LLVM IR and the script `bootstrap.ps1`. On Windows, that script compiles the IR with clang to `blood0.exe`, which is gapdiff.

[CONTRIBUTING.md](CONTRIBUTING.md#run-the-checks) lists the checks and what each of them covers.

`THIRD_PARTY_NOTICES` holds the licenses of the code from other projects in the binaries. `app/texts.blood` repeats it, the license and the word list notice, so that the binary can print them. After you change one of these files or update Blood, write both files again and commit them:

```sh
blood run tools -- texts
```

`blood run tools -- demo` records [docs/demo.gif](docs/demo.gif), the demo at the top of this page. It needs [vhs](https://github.com/charmbracelet/vhs), ttyd, ffmpeg and curl, and downloads the file that the demo compares. Run it again after a change to the screen.

To report a bug or send a change, see [CONTRIBUTING.md](CONTRIBUTING.md). To report a security problem, see [SECURITY.md](SECURITY.md).

## Project

| Document | What it says |
| --- | --- |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | The parts of gapdiff and the comparison protocol. |
| [docs/ASSURANCE.md](docs/ASSURANCE.md) | What you can expect in terms of security, and why. |
| [ROADMAP.md](ROADMAP.md) | What gapdiff will and will not do. |
| [GOVERNANCE.md](GOVERNANCE.md) | Who decides, and what happens if the maintainer stops. |
| [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) | How people in the project treat each other. |

## Limits

- Each fingerprint is 36 bits of a SHA-256 digest. Two different inputs show the same colour and words with a probability of about 1 in 69 billion. That catches accidental changes. It does not stop an attacker who can edit the file and try many versions until one matches.
- gapdiff keeps the file on disk and needs less than 20 MB of memory, also for a file of 1 GB. A file with very many lines needs a little more, 32 bytes for every 1,024 lines. A file that switches between LF and CRLF on every line needs up to 15 times its size. gapdiff refuses a file larger than 16 GB.
- gapdiff compares the file at the size it has when gapdiff starts, and reads it again from disk at later steps. If a part that it reads again has changed, gapdiff says so, gives no result and exits 2. Start again on both machines then. Lines added at the end while gapdiff runs are not compared and are no error.
- gapdiff compares one file per run.
- gapdiff splits lines on LF. A file that uses only CR as the line ending is one long line.
- Changes less than 3 lines apart can show as one range.
- If the two people realign at a wrong place where 3 lines happen to match, the ranges get larger than they need to be. The lines outside the ranges still match.
- The screen cuts long lines at its right edge. The fingerprint covers the whole line. A line cut before the right edge, because its characters have no width, ends in `…`.
- Two lines can look the same on the screen and still differ. Many characters have a double in another script, such as Latin `a` and Cyrillic `а`. An accented letter such as `é` is one character in some files, and `e` followed by a combining accent in others. gapdiff shows these characters as they are, so that text in any language stays readable. The fingerprints differ, and the range is reported.

## License

gapdiff is licensed under the Apache License 2.0. See [LICENSE](LICENSE).

The binary also contains code and data from other projects, under their own licenses:

- The BIP 39 English word list in `core/bip39.blood`, under the MIT License. See [the word list notice](core/bip39.NOTICE).
- Parts of Blood's standard library, runtime and terminal packages, under the MIT License. Blood's own notices name the projects that it builds on.
- On Linux, the C library musl, under the MIT License.

[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) holds the copyright notices and license texts of Blood and musl. Every release archive holds that file and the word list notice next to `LICENSE`. The binary carries all three as well, so a copy of the binary alone still has them:

```sh
gapdiff --licenses
```
