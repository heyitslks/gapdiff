# Security

## Report a vulnerability

Report it privately through GitHub: on the [Security tab](https://github.com/heyitslks/gapdiff/security) of this repository, choose **Report a vulnerability**. Only the maintainers see the report. Please do not open a public issue.

Say what an attacker can do, and include the gapdiff version (`gapdiff --version`), your platform, and the steps or file that show the problem.

The conversation about the report happens in its private advisory. A confirmed problem is fixed in a new release and published as a GitHub security advisory.

## Supported versions

Only the latest release gets fixes. gapdiff is one binary with no configuration, so upgrading means replacing the binary on both machines.

## Scope

gapdiff reads one file and never opens a network connection. These count as vulnerabilities:

- gapdiff reports two files as identical, or lists wrong places, without either person pressing a wrong key.
- A file makes gapdiff crash, hang, or write control sequences to the terminal.
- gapdiff writes a file, or opens a connection.
- A release archive whose signature or provenance verifies, as the README describes, but that was not built by this repository's release workflow.

A fingerprint collision found by trying many edits of a file is not, because the README's Limits section states it.
