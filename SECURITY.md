# Security policy

Gidora is in early development. **Until 1.0.0, don't use it for sensitive data
or expose it to the internet.**

## Reporting a problem before 1.0.0

Open an ordinary issue with the `security` label. Include the commit, the steps
to reproduce and what an attacker gains. Public tickets and pull requests are
fine at this stage, so problems can be seen and picked up like any other bug.

## What stays private

Never put these in an issue, pull request, commit or log:

- passwords, tokens or keys that work
- real people's data
- the address or account details of a live site

If something like that has leaked, or the report can't be explained without it,
email **security@occupysaas.com** instead. Revoke a leaked credential first:
deleting the text doesn't undo the leak.

## What to expect

This is a volunteer project, so there are no promised response times before
1.0.0. Fixes land on `main` and in the next release; older previews are not
patched.

## From 1.0.0

This policy will be replaced before 1.0.0 with private reporting, supported
versions and target response times.
