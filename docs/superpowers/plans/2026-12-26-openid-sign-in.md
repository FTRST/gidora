# OpenID Connect sign-in implementation plan

Follow [L1](../../designs/l1-openid-sign-in.md). Tests run in Actions.

- [x] In `internal/server/oidc_test.go`, serve discovery, keys and token
  exchange with httptest. Assert PKCE, cookie scope, callback redirects,
  session identity, project visibility and refusal without a session.
- [x] Add the three GETs to `api/overlay.json`. Pass `auth.OIDCConfig` from
  `cmd/gidora/main.go` through `internal/server/server.go` to OIDCRoutes.
  Reject incomplete settings before discovery. Mark direct imports in `go.mod`.
- [x] Add `oidc_links` and `oidc_attempts` in the new
  `internal/store/migrations/*_openid.sql`. Share session creation in
  `internal/auth/handlers.go`. Check active status under lock.
- [x] Implement discovery and token checks in `internal/auth/provider.go`,
  redirects, single use and account linking in `internal/auth/oidc.go`.
  Verify a failed discovery retries and a success stays cached.
- [x] Update `docs/compat/decisions.md`, `docs/known-gaps.md` and
  `CHANGELOG.md`. Check formatting, vet, types, UI, locales and both builds.

## Review Focus

- Escaped separators, control characters, repeated parameters and forged cookies.
- Wrong issuer, audience, azp, nonce or state, expired tokens and unsafe algorithms.
- String verification flags, reassigned addresses and simultaneous first use.
- Provider errors containing private data and a down provider during password use.
