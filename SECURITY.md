# Security policy

Hearthkey holds other people's secrets, so a security report comes before any other work.

## Reporting a vulnerability

Do not open a public issue, discussion or pull request for a vulnerability. Report it privately through GitHub instead: on this repository's **Security** tab, choose **Report a vulnerability** ([direct link](https://github.com/hearthkey/hearthkey/security/advisories/new)). Only the maintainers can see the report, and the fix is worked out in the same private advisory.

A useful report says:

- the version (`hearthkey-server -version`, or `version` from `GET /api/v1/status`), or the commit if you built from source;
- how the server was run: the image, a release binary or a source build, and whether `HEARTHKEY_ORGANIZATIONS` was on;
- what an attacker needs beforehand (no account, an account with a particular role, a machine identity, a position on the network) and what they gain;
- the steps or a proof of concept that reproduces it.

Never include real secrets, tokens or a production database in a report. Use a throwaway instance.

## What happens next

You get a reply in the advisory. Once the problem is confirmed, the fix is developed there, released, and the advisory published with a CVE where one applies. You are credited unless you ask not to be.

## Supported versions

Security fixes go into the latest release only. Before the first release, that means `main`.

## Scope

This repository holds the server and the web UI. In scope: anything that lets someone read, change or delete a secret, sign in, or act with more access than their roles grant; anything that weakens how values are encrypted at rest; and anything in the web UI that leaks a session or a secret value. Findings that depend only on an operator's own misconfiguration (a published database port, a world-readable `.env`) or on a compromised host are out of scope, though hardening suggestions are welcome as ordinary issues.
