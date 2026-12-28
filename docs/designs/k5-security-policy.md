# K5 Security policy for 1.0.0

[Issue 307](https://github.com/occupysaas/gidora/issues/307)

## Decisions

- **One open security ticket.** [#307](https://github.com/occupysaas/gidora/issues/307)
  is the only open issue with the `security` label. This change closes it.
  New problems are reported in private, not as public issues.
- **Where to report.** Email security@occupysaas.com, or open a private
  advisory on this repository. A report leaves out working credentials, real
  people's data, and the address of a live site.
- **Supported versions.** From 1.0.0, the latest release gets security fixes
  while it is the latest. The release before it gets them for 90 days after
  the newer one is published. Pre-releases, and every version before 1.0.0,
  do not. A published version is never replaced. Until the 1.0.0 tag, fixes
  still land on `main` and in the next preview, and older previews are not
  patched.
- **Response times** are targets for one maintainer, not a contract. Confirm
  receipt within 7 days. If someone who is not signed in can read or change
  other people's data, or take over an account, publish a fix or a way to
  block it within 30 days. Any other security problem is fixed in the next
  release, and within 90 days.
- **The old warning** not to use Gidora for sensitive data, or not to put it
  on the internet, comes out of the current docs. The notes on past previews
  stay as history. A paid review is out of scope, and the docs do not claim one.
