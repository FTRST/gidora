# L3 – Check with zeroauthy, and a setup guide

Issue [#92](https://github.com/occupysaas/gidora/issues/92) · [Plan](../superpowers/plans/2026-12-26-openid-provider-check.md)

## Why

The tests of [L1](l1-openid-sign-in.md) use a provider written for them, which
can share a misunderstanding with the code. A real one can't.

## Decisions

**A real browser.** The two sites have different addresses, so this also checks
that the callback's cookie survives the trip. A script with curl wouldn't.

**A job of its own.** It needs an empty database, a container and different
settings from the other browser tests. It runs when sign-in, its pages or the
check itself change, and for every release.

**The defaults of zeroauthy.** The application is set up as its console creates
one, so the guide and the check describe the same thing. The image is pinned by
digest. Everything in the seed file is public and only for this check.

**The certificate is really checked** by Gidora's server, through
`SSL_CERT_FILE`. Only the test browser ignores it.

**No other provider for now.** Each one costs time on every run and has to be
kept up to date. The guide lists what a provider needs. A report that one
doesn't work can become a check.

**No setting for certificate authorities.** Go already reads the system's, and
`/etc/ssl/certs` in the image takes another file.

## Left for later

Signing out at the provider too. Creating accounts is [L4](../paths/l4-openid-accounts.md).
