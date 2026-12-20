# Security

## Report a vulnerability

Report it privately through GitHub: on the [Security tab](https://github.com/heyitslks/gapdiff/security) of this repository, choose **Report a vulnerability**. Only the maintainers see the report. Please do not open a public issue.

Say what an attacker can do, and include the gapdiff version (`gapdiff --version`), your platform, and the steps or file that show the problem.

## What happens to a report

1. The maintainer answers in the private advisory within 14 days, and says whether the report is confirmed.
2. The maintainer and the reporter work on the fix in the private advisory. A fix comes with a test that fails without it.
3. The fix is released as a new version. The release notes name the fix.
4. The maintainer publishes the advisory after the release. The advisory credits the reporter by name, unless the reporter asks to stay anonymous.

If a report is not a vulnerability under the scope below, the maintainer says why, and the reporter can open a public issue.

## Supported versions

Only the latest release gets fixes. gapdiff is one binary with no configuration, so upgrading means replacing the binary on both machines.

## Scope

[The security assurance case](docs/ASSURANCE.md) states what you can and cannot expect from gapdiff, the threat model, and why gapdiff meets its requirements.

gapdiff reads one file and never opens a network connection. These count as vulnerabilities:

- gapdiff reports two files as identical, or lists wrong places, without either person pressing a wrong key.
- A file makes gapdiff crash, hang, or write control sequences to the terminal.
- gapdiff writes a file, or opens a connection.
- A release archive whose signature or provenance verifies, as the README describes, but that was not built by this repository's release workflow.

A fingerprint collision found by trying many edits of a file is not, because the README's Limits section states it.
