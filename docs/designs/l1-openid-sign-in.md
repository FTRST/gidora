# L1 – Sign in with OpenID Connect

Issue [#90](https://github.com/occupysaas/gidora/issues/90) · [Plan](../superpowers/plans/2026-12-26-openid-sign-in.md)

## Why

People with accounts here should be able to use their organization's sign-in.
Their rights still come from Gidora.

## Decisions

**One provider per server.** This fits one organization and avoids a provider
picker. Set GIDORA_URL and register that origin plus
`/rest/gidora/1/oidc/callback` as the exact redirect URI. Taking the host from
the request would let a caller choose where the provider sends a code.
Set GIDORA_OIDC_ISSUER and GIDORA_OIDC_CLIENT_ID. Leave GIDORA_OIDC_CLIENT_SECRET
empty for a public client. GIDORA_OIDC_NAME defaults to “single sign-on”.
Use HTTPS for the issuer except on loopback. Discover on demand and cache a
success until restart. Allow ten seconds for discovery or a provider request.
Use HTTPS except on loopback for discovered endpoints too. Refuse server-side
redirects so a code or secret cannot be forwarded. A failure leaves passwords working.

**Trust the provider to verify email addresses.** A false claim of verification
can give someone another person's unlinked account, even an administrator's.
Without verification there is no first sign-in. Require the JSON boolean true
and an existing active account with that address, ignoring case. The unique
email index gives at most one match. Lock the account and save the link and
session together. Unique keys protect both ends in a race. After linking, use
only issuer and subject. Matching by email every time would let a reassigned
address take over an account. Deactivation keeps the link and blocks sign-in.

**One attempt per browser.** Use the code flow with S256 PKCE, state and nonce.
A ten-minute HttpOnly Lax cookie goes only to the callback, even on the return
trip from another site. Set Secure on HTTPS. Delete its hash from PostgreSQL
on arrival, even for a refused attempt. Clearing the browser cookie alone
would allow two requests with the same cookie. Shared storage works across
servers. Starting a new attempt sweeps expired hashes. Limit the return path
to 2,500 bytes so the whole cookie fits in 4 KiB.

## What changes

Three public GETs under `/rest/gidora/1/oidc` report enabled and name, start
sign-in and handle the callback. Keep the return path local, defaulting to
`/`. Redirect errors to `/sign-in?error=` with oidc-unavailable, oidc-refused,
oidc-expired, oidc-unverified, oidc-no-account or oidc-inactive. Keep provider
messages out of logs and URLs.

Use OpenID Connect Core and Discovery and RFCs 6749, 7636, 9207 and 9700.
Request openid, email and profile. Check response issuer if present. Use
go-oidc for asymmetric signature, issuer, audience and expiry. Also require
an exact issuer, subject and matching nonce. Require azp for multiple
audiences and check it whenever present. Keep no provider tokens.
Both sign-in methods create the same session. Sign-out ends it only here.

## Tests

Use PostgreSQL and a local provider that signs tokens. Check claims, replay,
redirects, discovery recovery, concurrent links, changed addresses, project
privacy and sign-out. Run tests in Actions.

## Left for later

L2 adds the pages and unlinking. L4 covers creating accounts. No SAML or SCIM.
