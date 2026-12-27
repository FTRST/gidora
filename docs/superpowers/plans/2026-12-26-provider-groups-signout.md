# Groups and signing out with more providers: implementation plan

**Spec:** [L8](../../designs/l8-provider-groups-signout.md)

- [x] Migration `group_problems (provider, problem, at)`.
- [x] Contract: `signOut` also answers 200 with `SignedOut { url }`. `finishSignOut` at
  `GET /rest/gidora/1/oidc/signed-out`. `SignInSettings.providers` become `ProviderSettings`
  with `groupsClaim`, `signOut`, `groupsProblem` and `groupsProblemAt`.
- [x] `internal/auth/oidc_config.go`: `GIDORA_OIDC_SIGN_OUT`, only `true` or `false`.
- [x] `internal/auth/provider_groups.go`: `findClaim(claims, name)` looks for the longest name
  at each level. `(*identity).readGroups(claims, name)` sets the groups or the problem.
  `followGroups` saves the problem.
- [x] `internal/auth/userinfo.go`: `(*openID).groupsMatter(ctx, p)` and
  `(*endpoints).askGroups(ctx, person, accessToken, claim)`.
- [x] `internal/auth/oidc_sign_out.go`: `(*openID).signOutAddress(w, issuer)` and
  `(*openID).signedOut(w, r)`. `signOut` in `handlers.go` uses the first after deleting.
- [x] `session.ts`, `AccountPage.vue`, `SignInPage.vue`, `SignInSettings.vue`, five
  languages and the mock server.
- [x] `compat/zeroauthy*` and `web/provider/zeroauthy.spec.ts`.
- [x] `cmd/gidora`, `compose.yaml`, guide, changelog, known gaps and decisions.

## Tests

`internal/auth/claims_test.go`: `findClaim` with a plain name, a URL, a path, a name with dots
inside a path, `null`, and a path through a text.

`internal/auth/oidc_config_test.go`: a sign-out setting that is neither `true` nor `false`
stops the start and isn't printed.

`internal/server/oidc_userinfo_test.go`:

- With the claim in the ID token, nobody asks. Neither if nothing is mapped, another
  provider decides, or SCIM does.
- Without it, the groups from userinfo count, also for administrators and inside a claim.
- Another `sub`, 302, 500, too much, not JSON: signed in, groups as before, and the settings
  name the problem without the person.
- The access token is in no redirect.

`internal/server/oidc_sign_out_test.go`:

- 200 with the address: `client_id`, the fixed return address and `state`, no token. The
  session no longer works. A second time: 204.
- 204 for a password, the other provider, the setting off, no endpoint, plain HTTP, and
  a provider that is down or doesn't answer.
- Another site gets 403 and the session stays.
- Coming back with the right, a wrong, no and two `state`, always to the sign-in page. A
  session that began meanwhile stays.

`web/e2e/provider-sign-out.spec.ts`: signing out through the provider and back, a session
with a password, settings with a problem, width and accessibility.

## Review Focus

1. A claim called `a.b` next to a claim `a` with `b` in it.
2. A provider that is down right after Gidora started, with many people signing out.
3. An endpoint of the provider that already has a query.
4. A userinfo answer about another person.
5. A tab with the old web app that signs out and gets 200.
