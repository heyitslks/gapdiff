# Undo, help and quit

A person can take back a wrong key with `u`, read the one rule with `?`, and leave with `q` or Ctrl+C from any state. Each state accepts only the keys its footer lists.

## Sub-features

- `undo-step` returns to the previous step with the same question and fingerprint.
- `undo-from-result` returns from the result screen to the round before it.
- `help-toggle` shows and hides the help text without changing the step.
- `keys-ignored` leaves the screen unchanged for a key the state does not accept.
- `cursor-limits` keeps the realign cursor between the first differing line and the end of the file.
- `quit-anywhere` exits on `q` or Ctrl+C in every state, with code 2 before the result.

## How to get to it (user POV)

- Press `u` after any answered step.
- Press `?` on any screen, and `?` again to hide it.
- Press `q` or Ctrl+C on any screen.

## Driving it with verify

Preconditions:

- `verify doctor` reports no `FAIL`.

- **One run for all of it.** Run `verify keys undo-help $W/fixtures/edited.conf 80 24 d d u u '?' '?' d d d d d d k j j G d s u`. It prints one line per key and `exit code 2`, because it ends before the result.
- **Undo a step.** Lines `01-d.txt` and `03-u.txt` both read `step 2   rest` with the same fingerprint. Lines `00-start.txt` and `04-u.txt` both read `step 1   bytes` with the same fingerprint.
- **Help.** `$E/undo-help/05-help.txt` contains `The one rule: both people press the same key.` and still shows `Step 1`. `06-help.txt` no longer contains that sentence.
- **Cursor floor.** Line `12-d.txt` reads `realign` with `cursor at line 1`, and `13-k.txt` after `k` reads the same line and fingerprint.
- **Cursor moves.** `14-j.txt` reads `cursor at line 2` with a new fingerprint. `16-G.txt` reads `cursor at end of file`.
- **Ignored key.** `17-d.txt` after `d` in realign reads the same step, fingerprint and cursor as `16-G.txt`.
- **Undo from the result.** `18-s.txt` reads `step 8   done`. `19-u.txt` reads `step 7   realign` with the cursor back at the end of the file.
- **Quit mid-run.** Run `verify keys quit-early $W/fixtures/edited.conf 80 24 d q`. It prints `exit code 2` and `$E/quit-early/after-quit.txt` contains no result text.
- **Ctrl+C.** Run `verify keys quit-ctrlc $W/fixtures/edited.conf 80 24 d ctrl+c`. It prints `exit code 2`.

## Gotchas

- Quote `'?'` so the shell does not expand it as a file pattern.
- Undo restores the realign cursor to where it was when `s` was pressed, not to the first differing line.
- Moving the realign cursor is not a step. The step number stays the same while `j` and `k` change the fingerprint.
- Quitting before the result screen prints nothing. An empty `after-quit.txt` is correct there.
- `keys` presses `q` itself at the end when gapdiff is still running. Do not add a final `q` unless quitting is what you are proving.
- While a person types words after `/` in a realign round, `q`, `u` and `?` do not act as keys. Only Ctrl+C quits.
