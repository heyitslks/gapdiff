---
name: prove-session
description: Check that gapdiff's comparison protocol always leads two honest people to a true answer. Use this before finishing any change to core/protocol.blood, core/fingerprint.blood, core/document.blood or core/screen.blood, that is to the rounds, the search, realign, undo, or what a fingerprint covers. It runs Blood's model checker over every pair of small files, and plants mistakes to show that the tests can fail.
---

# Prove the comparison protocol

gapdiff promises that two people who press the same key at every step end with a true answer. A wrong answer is silent. The screen says "identical" or leaves a line out, and nobody can tell. The tests of `core` look for such a case.

```sh
blood test core                    # about 20 seconds
blood run tools -- mistakes        # about a minute on all cores
```

## What the tests require

| Test file | What is checked | For which cases |
| --- | --- | --- |
| `protocol_tests.blood` | Both sides stay in the same round. The result is true. A search ends at the first line that differs. Places pair up, and every line outside them is the same. Every run ends. | Every pair of files of up to 8 lines out of 2 letters. Every single edit in files of up to 100 lines, and every two edits in files of up to 18. Every place where the two people can realign. |
| `protocol_tests.blood` | Every question is about lines of the file, and every search ends, whatever one person presses. Undo goes back to exactly the step before. | Files of up to 40 lines, every key at every state. |
| `document_tests.blood`, `fingerprint_tests.blood` | Lines and fingerprints are those of a plain and slow computation. | Random files, around the borders of chunks and leaves, on one core and on all. |
| `screen_tests.blood` | Two real screens over two real files, with real fingerprints, do what the ideal protocol does. | Every pair of small files. |
| `screen_tests.blood` | The printed format and the lines give back the file, byte for byte. A person can quit from everywhere. A result after undo keeps nothing of the result before. | Random files and keys. |
| `recorded_tests.blood` | The fingerprints are those that gapdiff 0.3.0 shows. | 301 fingerprints of 13 files, and the facts of these files. |

The model checker runs `Round.next` itself and no copy of it. It decides "same" by comparing lines, so it says nothing about two different ranges with the same fingerprint. With 36 bits, that happens once in about 69 billion.

## Read a failure

A failure names the property that broke, such as "a search ends at the first line that differs", and how many steps lead there. A property test prints the smallest case that it found, as the numbers it drew and the values that it compared. Every failure ends with the command that runs only that test again. `blood test core --trace -k "<name of the test>"` shows the run in detail.

Decide which of these it is:

1. **A mistake in gapdiff.** The steps are ones that real people could take. Fix the code. Do not weaken the property or make the bounds smaller.
2. **A change that was meant.** Change the property and say in the pull request which one and why.
3. **A mistake in the test.** Fix the test, and say so.

If `recorded_tests.blood` fails, two versions of gapdiff would show different words for the same file. That is a breaking change, also if everything else passes.

## Show that the tests can fail

`tools/mistakes.blood` lists mistakes, each as a text in `core`, what to put in its place, and the test that must notice. The command copies the repository to temporary folders, plants one mistake at a time, and runs the test that the mistake names. It first runs all tests without a mistake, and they must pass.

- **"not noticed by the test"** means that this test passed. Make the test stricter, or find out why the mistake makes no difference.
- **"does not hold this once"** means that the code changed. Change the entry to fit the new code.

Add a mistake for every new property.
