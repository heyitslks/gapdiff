# gapdiff verification map

This directory is the maintained source for verifying the user-facing behaviour of gapdiff. Read this index before driving the program, then use the matching feature file as the recipe.

## Baseline preconditions

- Run every command from the repository root.
- `verify` means `.claude/skills/verify-gapdiff/verify`.
- Run `verify build`, then `verify doctor`, and require every line to start with `ok`.
- `$W` means `${GAPDIFF_VERIFY_DIR:-${TMPDIR:-/tmp}/gapdiff-verify}/work` and `$E` means the sibling `evidence` folder. Set both in your shell before copying commands.
- The fixtures in `$W/fixtures` are `base.conf` (90 lines), `edited.conf` (line 12 changed, three lines inserted after line 40, line 61 deleted, a trailing space on line 75), `crlf.conf` (CRLF line endings) and `same.conf` (a copy).
- Never drive a gapdiff process this run did not start.

## Driving conventions

- Two-person behaviour goes through `verify pair <name> <fileA> <fileB> [cols rows]`.
- One-person behaviour goes through `verify keys <name> <file> <cols> <rows> [key ...]`.
- Command-line behaviour runs `$W/bin/gapdiff` directly with stdout, stderr and the exit code captured.
- Treat every command as literal. Keep the drive name, it becomes the evidence folder.
- Identify rounds by the question line and the `Step N` counter, never by screen coordinates.
- gapdiff changes nothing on disk, so no state needs restoring between drives.

## Proof and skip reporting

- Capture the action and the resulting state. For `pair` that is `transcript.txt` plus the saved screens. For `keys` that is the per-key screens.
- Check both sides of a pair.
- Check every located difference against `diff-says.txt`, which the helper writes from `diff fileA fileB`.
- Command-line proof includes the command, stdout, stderr and the exit code.
- Record the feature ID and the evidence folder with every claim.
- Report a path you could not drive with the attempted command and what stopped it.
- Do not report one sub-feature as verified through a different one.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behaviour. It then uses exactly four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behaviour.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with verify` starts with `Preconditions:` and uses labelled bullets that pair each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands and observable proof.

## Features

- [Whole-file verdict](./whole-file-verdict.md) covers identical files and files that differ only in line endings, BOM or final newline.
- [Locate differences](./locate-differences.md) covers the search rounds, the realign cursor, the result list and the printed result.
- [Undo, help and quit](./undo-help-quit.md) covers `u`, `?`, `q`, Ctrl+C and the keys each state accepts.
- [Screen layout](./screen-layout.md) covers the colour block, the file view marks, and small terminals.
- [Command line](./command-line.md) covers `--help`, `--version` and argument errors.
