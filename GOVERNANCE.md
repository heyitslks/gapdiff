# Governance

gapdiff has one maintainer, who makes every final decision. This page says who holds which role, what each role must do, how a decision is made, and what happens if the maintainer stops.

## Roles

| Role | Who | Rights |
| --- | --- | --- |
| Maintainer | Lukas Marquardt ([@heyitslks](https://github.com/heyitslks)) | Admin on the repository. Merges pull requests, cuts releases, and handles vulnerability reports. |
| Contributor | Anyone who opens an issue or a pull request | None on the repository. |

### What the maintainer must do

- Answer issues and pull requests.
- Review every pull request against the [requirements for a change](CONTRIBUTING.md#requirements-for-a-change), and merge it only when it meets all of them.
- Answer vulnerability reports and fix confirmed ones, as [SECURITY.md](SECURITY.md) describes.
- Cut releases by merging the release pull request. The [release workflow](.github/workflows/release.yml) builds, signs and publishes the archives.
- Keep the dependencies and the pinned GitHub Actions current. Dependabot opens the pull requests.
- Keep the documentation true for the latest release.
- Enforce the [code of conduct](CODE_OF_CONDUCT.md).

### What a contributor must do

- Follow [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md).

## How decisions are made

A decision about a change happens in its issue or pull request, in public. Anyone can argue for or against it there. The maintainer decides and gives the reason in the same thread.

[ROADMAP.md](ROADMAP.md) lists what gapdiff will and will not do. A request that conflicts with the roadmap is declined unless the roadmap changes first. A change to the roadmap or to this page is a pull request like any other.

A report under the code of conduct goes to the maintainer in private, and the maintainer decides it.

## How to become a maintainer

The maintainer can invite a contributor who has sent several changes that were merged, and who has reviewed the changes of other people. A second maintainer gets the same rights and duties as the first. Two maintainers decide by agreement. If they cannot agree, the first maintainer decides.

## If the maintainer stops

A person who takes over needs two things: ownership of the repository `heyitslks/gapdiff` on GitHub, and the project's entry on bestpractices.dev. The repository belongs to the maintainer's personal account, so only that account has admin rights. Ownership can pass through GitHub's account successor setting, or through a transfer of the repository to an organization with a second owner. Nothing else is held by a person.

- A release needs no signing key. The release workflow signs with Sigstore, with the identity of the workflow run.
- The project has no domain, no package registry account, and no paid service.
- Every setting that CI and the release depend on is in the repository, except the branch ruleset and the private vulnerability reports, which the owner of the repository controls.

Today the maintainer has not named a successor, and no second person owns the repository. Until then, the project depends on one person. The Apache License 2.0 lets anyone continue gapdiff from a fork. The signatures of a fork's releases name the fork's repository, not this one.
