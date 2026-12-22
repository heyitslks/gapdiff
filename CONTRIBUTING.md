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

- **Tests.** A new feature comes with tests of that feature. A bug fix comes with a test that fails without the fix. The tests go in the `_test.go` file next to the code and run with `go test ./...`. The tests cover at least 90% of the statements, and `scripts/coverage.sh` fails below that.
- **Format and lint.** `gofmt` changes nothing, and golangci-lint reports nothing with [.golangci.yml](.golangci.yml). Fix a finding. If a finding is wrong, silence it at its line with `//nolint:<linter> // <reason>`.
- **No network.** gapdiff never opens a connection. The build fails if the binary links code from Go's `net` package.
- **Current license notices.** If you add, remove, or update a Go module, run `go run ./scripts/notices` and commit `THIRD_PARTY_NOTICES`.
- **Copyright and license lines.** Every `.go`, `.sh` and `.yml` file and every script starts with the lines `Copyright the gapdiff contributors.` and `SPDX-License-Identifier: Apache-2.0`. `scripts/headers.sh -fix` adds them to a new file.
- **Pull request title.** The title is a [conventional commit](https://www.conventionalcommits.org/), such as `fix(tui): keep the cursor on the screen`. See [Pull request titles](#pull-request-titles).
- **Sign-off.** Every commit ends with the line `Signed-off-by: Your Name <your@email>`, with the name and email of the commit's author. With that line you certify the [Developer Certificate of Origin](https://developercertificate.org/), which says that you have the right to send the change under the project's license. `git commit -s` adds the line, and `git rebase --signoff main` adds it to commits you already made. `scripts/dco.sh` checks it in CI.
- **Signed commits.** `main` accepts only signed commits. See GitHub's guide to [commit signature verification](https://docs.github.com/en/authentication/managing-commit-signature-verification).
- **Green CI.** Every job of the CI workflow and the CodeQL scan pass.

### Coding standards

Go code follows [Effective Go](https://go.dev/doc/effective_go) and the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments). `gofumpt` and `goimports` set the format, and the linters in [.golangci.yml](.golangci.yml) enforce the rest. Shell scripts are POSIX `sh` and pass [ShellCheck](https://www.shellcheck.net/). Workflows pass actionlint and zizmor, and pin every action to a commit. CI runs all of these tools.

Documentation is written for a reader who is new to the project: short sentences, one name for each thing, and commands that can be copied.

### How a change is reviewed

The maintainer reviews every pull request. No change reaches `main` without a pull request, and the maintainer's own changes go through the same checks.

The review checks these points:

- The change fits the [roadmap](ROADMAP.md) and does one thing.
- The change meets every requirement in the list above.
- The tests fail without the change and describe what a user sees, not how the code is built.
- A change to the comparison protocol keeps the properties in the [prove-session guide](.claude/skills/prove-session/SKILL.md), and the guide still describes the code.
- A change to what reaches the terminal keeps every byte of the file behind `visible` in `internal/tui/visible.go`.
- A new dependency is needed, is maintained, has a license that Apache 2.0 can include, and does not link Go's `net` package.
- A change to a workflow keeps every action pinned and adds no permission that the job does not need.
- The documentation is still true.

The maintainer answers with comments on the pull request. A pull request is merged when every comment is resolved and CI is green. A pull request that the maintainer declines gets the reason in a comment.

gapdiff has one maintainer, so the maintainer's own changes get no review by a second person. [GOVERNANCE.md](GOVERNANCE.md) describes how that can change.

### Run the checks

You need Go 1.27 or later.

```sh
scripts/check.sh
```

`scripts/check.sh` runs `gofmt`, `go vet`, and the tests, checks the copyright and license lines and `THIRD_PARTY_NOTICES`, and builds the binary with the release settings. CI runs more checks. You can run these checks before you push:

```sh
golangci-lint run                       # the linters, with the version in .github/workflows/ci.yml
go test -race -shuffle=on ./...         # the tests, with the race detector
scripts/coverage.sh                     # the tests, with the 90% statement coverage minimum
scripts/fuzz.sh 30s                     # every fuzz target, for 30 seconds each
```

If fuzzing finds a failing input, `go test` writes the input to the `testdata/fuzz` folder of the package. Commit that file with your fix. `go test` runs the input from then on.

### Changes to the comparison protocol

`internal/session/session.go`, `internal/fingerprint/fingerprint.go`, `internal/text/text.go`, and `internal/text/reader.go` decide whether gapdiff gives a true answer. An exhaustive check runs these four files over every pair of small files and every sequence of keys. If you change one of these files, run the check:

```sh
.claude/skills/prove-session/prove
```

The check takes about 50 seconds. [The prove-session guide](.claude/skills/prove-session/SKILL.md) explains what the check covers and how to record that the check still describes your change. CI fails until you do.

### Pull request titles

A pull request is squashed into one commit, and its title becomes the commit message. release-please reads the type of that commit to choose the next version and to write the changelog.

| Type | Use it for | Release |
| --- | --- | --- |
| `feat` | A new feature that a user can see. | Minor |
| `fix` | A bug fix that a user can see. | Patch |
| `deps` | An update of a Go module in the binary. | Patch |
| `docs`, `test`, `ci`, `build`, `refactor`, `chore` | Everything else. | None |

Write the subject as what the change does for the user, because the subject of a `feat` or a `fix` is the line in the release notes.

## License

gapdiff is licensed under the [Apache License 2.0](LICENSE). Under section 5 of that license, you submit your contribution under the same license.
