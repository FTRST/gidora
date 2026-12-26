# New accounts and required single sign-on: implementation plan

**Spec:** [L4](../../designs/l4-openid-accounts.md)

- [x] Migration 0020: `sign_in_settings` and `sessions.issuer`.
- [x] `auth.startSession` saves the issuer; `linkedAccount` calls `newAccount` for listed domains.
- [x] `passwordsAllowed` before sign-in, password changes, links and unlinking.
- [x] Settings operations, contract, types and mock.
- [x] `gidora allow-passwords`, and the demo turns passwords on.
- [x] Settings page; sign-in, account and People pages without passwords; five languages.
- [x] Server, browser and zeroauthy tests.
- [x] Guide, changelog and compatibility decisions.
