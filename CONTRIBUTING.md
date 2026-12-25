# Contribute to gapdiff

Everyone who takes part follows the [code of conduct](CODE_OF_CONDUCT.md). [GOVERNANCE.md](GOVERNANCE.md) says who decides, and [ROADMAP.md](ROADMAP.md) says what gapdiff will and will not do.

## Report a bug or ask for a feature

Open an issue in the [issue tracker](https://github.com/heyitslks/gapdiff/issues). Write in English.

For a bug, include these facts:

- The gapdiff version, from `gapdiff --version`, and your platform.
- The keys that both people pressed, and what each screen showed.
- What you expected to see.
- The two files, or two small files that show the same problem, if you can share them.

Do not report a security problem in a public issue. Follow [SECURITY.md](SECURITY.md).

## Find a first task

Issues with the label [good first issue](https://github.com/heyitslks/gapdiff/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) are small and need no knowledge of the comparison protocol. Comment on the issue before you start, so that two people do not do the same work.

## Send a change

Every change reaches `main` through a pull request on GitHub. For a change larger than a small fix, open an issue first, so that you know the change fits before you write it.

1. Fork the repository and create a branch from `main`.
2. Make the change, with its tests.
3. Run the checks.
4. Open a pull request. Say why the change is needed and how you verified it.

### Requirements for a change

A pull request is merged only when it meets all of these requirements:

- **Tests.** A new feature comes with tests of that feature. A bug fix comes with a test that fails without the fix. The tests go in the `_tests.blood` file next to the code. [How to test a change](#how-to-test-a-change) says which kind of test fits.
- **Types and lint.** `blood check` accepts the code, and `blood lint` gives no warning. Its advices are suggestions.
- **No new capability.** `core` has no capability, and its code needs no service but `document.Source` and `std.tasks.Tasks`. `app` never gets `.Net` or `.Process`, because gapdiff opens no connection and starts no program.
- **Current texts.** `blood run tools -- texts --check` passes. If you change a license text or update Blood, run `blood run tools -- texts` and commit what it writes.
- **Copyright and license lines.** Every `.blood` file with code and every `.yml` file starts with the lines `Copyright the gapdiff contributors.` and `SPDX-License-Identifier: Apache-2.0`. `blood run tools -- headers --fix` adds them to a new file.
- **Pull request title.** The title is a [conventional commit](https://www.conventionalcommits.org/), such as `fix(tui): keep the cursor on the screen`. See [Pull request titles](#pull-request-titles).
- **Sign-off.** Every commit ends with the line `Signed-off-by: Your Name <your@email>`, with the name and email of the commit's author. With that line you certify the [Developer Certificate of Origin](https://developercertificate.org/), which says that you have the right to send the change under the project's license. `git commit -s` adds the line, and `git rebase --signoff main` adds it to commits you already made. CI checks it.
- **Signed commits.** `main` accepts only signed commits. See GitHub's guide to [commit signature verification](https://docs.github.com/en/authentication/managing-commit-signature-verification).
- **Green CI.** Every job of the CI workflow and the CodeQL scan pass.

### Coding standards

Blood code follows the [Blood style guide](https://github.com/anomalyco/blood/blob/v0.0.23/docs/style.md). These rules are for this repository:

- Code that decides something belongs in `core`, as a pure function or a value. `app` only connects `core` to the machine.
- A function says what it needs and how it fails in its signature. Do not catch a failure to hide it.
- Name what a function is for. A comment says why, and only where the code cannot.

New commands for the repository go in `tools`, in Blood. The steps in the workflows and in `.github/actions`, and `.clusterfuzzlite/build.sh`, are the only shell code. Workflows pass actionlint and zizmor, and pin every action to a commit.

Documentation is written for a reader who is new to the project: short sentences, one name for each thing, and commands that can be copied.

### How a change is reviewed

The maintainer reviews every pull request. No change reaches `main` without a pull request, and the maintainer's own changes go through the same checks.

The review checks these points:

- The change fits the [roadmap](ROADMAP.md) and does one thing.
- The change meets every requirement in the list above.
- The tests fail without the change and describe what a user sees, not how the code is built.
- A change to the comparison protocol keeps the properties in `core/protocol_tests.blood`, or the pull request says which property changes and why.
- A change to what reaches the terminal keeps every byte of the file behind `visible` in `core/visible.blood`.
- A new dependency is needed, is maintained, has a license that Apache 2.0 can include, and gets no capability that it does not need.
- A change to a workflow keeps every action pinned and adds no permission that the job does not need.
- The documentation is still true.

The maintainer answers with comments on the pull request. A pull request is merged when every comment is resolved and CI is green. A pull request that the maintainer declines gets the reason in a comment.

gapdiff has one maintainer, so the maintainer's own changes get no review by a second person. [GOVERNANCE.md](GOVERNANCE.md) describes how that can change.

### Run the checks

You need [Blood](https://blood-lang.org/) 0.0.23 and, on Linux, clang and lld. On Windows, you need LLVM 16 or later, the Visual Studio Build Tools with the C++ workload, and Git Bash to run the commands in. Run Blood's commands one after the other. Two at once in the same folder cancel each other.

```sh
blood check                             # types, ownership, effects and capabilities
blood lint                              # must give no warning
blood test core --timeout 120           # everything that decides a result, about 20 seconds
blood test app                          # the command line and the keys
blood test tools                        # the commands of this repository
blood run tools -- texts --check        # the license texts are current
blood run tools -- headers              # every file has the copyright and license lines
```

These checks take longer, or need the built program. CI runs them too:

```sh
blood build app --release -o gapdiff
blood run drive -- check ./gapdiff      # two real programs in two terminals, compared with diff
blood run tools -- mistakes             # plants mistakes in core, a minute on all cores
blood test core --asan --timeout 300    # also with --ubsan, and --tsan for tests that use threads
```

CI also fuzzes the screen with [ClusterFuzzLite](https://google.github.io/clusterfuzzlite/). To run the same target for a minute, you need Docker on an x86-64 machine:

```sh
docker build --platform linux/amd64 -t gapdiff-fuzz -f .clusterfuzzlite/Dockerfile .
docker run --rm --platform linux/amd64 -e FUZZING_LANGUAGE=c++ -v "$PWD/dist/fuzz:/out" gapdiff-fuzz \
  sh -c 'compile && cd /out && ./screen -max_total_time=60'
```

If the target finds a mistake, it stops and writes the input to a file in `dist/fuzz`. A Mac with Apple silicon cannot do this, because Rosetta cannot start Blood, and the address sanitizer does not run in QEMU.

### How to test a change

Most of gapdiff can be tested for every case, or for random cases against a plain rule. Prefer that over single examples.

| What you change | Where the tests are | Kind of test |
| --- | --- | --- |
| The rounds, the search, realign or undo | `core/protocol_tests.blood` | The model checker walks every state that two people can reach. |
| How a file is read or what a fingerprint covers | `core/document_tests.blood`, `core/fingerprint_tests.blood` | Property tests compare random files with a plain and slow way to compute the same. |
| What a screen shows | `core/screen_tests.blood`, `core/visible_tests.blood` | Property tests over random files, keys and terminal sizes. |
| The command line, the terminal or a system call | `drive/check.blood` | The real program in a pseudo-terminal. |

`core/recorded_tests.blood` holds fingerprints that release 0.3.0 showed. If that test fails, two people with different versions of gapdiff would see different words for the same file. Do not change the recorded values to make it pass.

After you change `core`, add a mistake to `tools/mistakes.blood` and name your new test there. `blood run tools -- mistakes` plants the mistake and requires that this test fails.

### Update Blood

Dependabot does not know Blood, so a person updates it. Blood changes a lot between versions before 1.0.

1. Read the notes of the new release, and look whether it settles an issue with the label [`waiting for Blood`](https://github.com/heyitslks/gapdiff/labels/waiting%20for%20Blood).
2. Change the version in `workspace.blood`, and the version and the five checksums in `.github/actions/blood/action.yml`. Those of the four archives are in the `SHA256SUMS.txt` of the Blood release. The fifth is that of the Windows installer, `tools/install/install.ps1` at the tag of the release. Read what changed in it, and compute its checksum with `shasum -a 256`.
3. Run `blood pkg lock` and `blood run tools -- texts`.
4. Run all checks above, and commit the changed files with the update.
5. Change the version in this file, in the README and in [docs/ASSURANCE.md](docs/ASSURANCE.md), and read there what gapdiff trusts Blood for.

### Pull request titles

A pull request is squashed into one commit, and its title becomes the commit message. release-please reads the type of that commit to choose the next version and to write the changelog.

| Type | Use it for | Release |
| --- | --- | --- |
| `feat` | A new feature that a user can see. | Minor |
| `fix` | A bug fix that a user can see. | Patch |
| `deps` | An update of Blood or of a package in the binary. | Patch |
| `docs`, `test`, `ci`, `build`, `refactor`, `chore` | Everything else. | None |

Write the subject as what the change does for the user, because the subject of a `feat` or a `fix` is the line in the release notes.

## License

gapdiff is licensed under the [Apache License 2.0](LICENSE). Under section 5 of that license, you submit your contribution under the same license.
