# Roadmap

This page says what gapdiff intends to do and not to do until the end of 2027. It is a statement of direction, not a promise of dates. To propose a change to it, open an issue.

## What gapdiff will keep doing

- Compare one text file between two machines that share no data channel, with one binary and no configuration.
- Give a true answer when both people press the same keys. Every change to the comparison protocol passes the model checks in `core/protocol_tests.blood`.
- Build signed releases for Linux on x86-64 and ARM64, and for macOS on Apple silicon. Keep the builds for these platforms reproducible.
- Update dependencies each week, and release a fix for a confirmed vulnerability.

## What is planned

- **Reach 1.0.** Release 1.0 once the comparison protocol has stayed the same across several releases, and Blood, the language gapdiff is written in, has a stable release. Until then, use the same version on both machines.
- **Smaller limits.** Work on the items in the README's [Limits](README.md#limits) section that people report as a problem in practice, starting with files that use only CR as the line ending.
- **Windows without a caveat.** Windows support is experimental in Blood, so it is experimental here. Make the Windows build reproducible, and drop the word "experimental" once Blood does.
- **Fuzzing.** Add coverage-guided fuzzing for files, keys and terminal sizes with Blood's own tools.
- **A second maintainer.** Find a person who can review changes and take over the project. [GOVERNANCE.md](GOVERNANCE.md) describes the role.
- **OpenSSF Best Practices.** Reach the Silver badge, and meet every Gold criterion that one maintainer can meet.

## What gapdiff will not do

- **Open a network connection.** Not for updates, telemetry, or a comparison over a network. The program does not have the capability, so the compiler refuses code that tries.
- **Write a file.** gapdiff reads one file and prints to the terminal.
- **Merge or edit files.** gapdiff shows where two files differ. Changing them is the job of an editor.
- **Compare folders, or more than one file per run.** To compare many files, compare an archive or a list of checksums.
- **Resist an attacker who can edit the file and try many versions.** A fingerprint has 36 bits, so that two people can read it aloud. For that threat, compare a full SHA-256 digest.
- **Read a configuration file or an environment variable that changes the comparison.** Both sides must behave the same with nothing to set up.
