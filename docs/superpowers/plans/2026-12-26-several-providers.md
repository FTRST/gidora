# Several sign-in providers: implementation plan

**Spec:** [L6](../../designs/l6-several-providers.md)

- [x] Migration: `oidc_links` unique on account and issuer, `oidc_attempts.session_hash`,
  `account_domains (domain, provider)` and `sign_in_settings.groups_provider`.
- [x] `internal/auth/oidc_config.go`: `ReadOIDC(environ)` finds the providers and
  `checkOIDC(configs, origin)` refuses incomplete ones. `cmd/gidora` passes the list on.
- [x] `internal/auth/provider.go`: `openID` holds a list of `provider`, each with its own
  callback, lock and discovery. `issuers()` lists those that work.
- [x] `internal/auth/oidc.go`: `takeAttempt` ends an attempt for whichever provider it was,
  `callback` refuses one for another, `linkedAccount` applies the rules about addresses.
- [x] `internal/auth/oidc_link.go`: `confirm` checks account, session and password under
  lock. `startLink`, `finishLink` and `unlink` use it.
- [x] `followGroups` returns early unless the provider decides. `setAdministrator` counts
  links to `issuers()`. The settings check provider IDs.
- [x] Contract, mock server, `SignInPage.vue`, `OidcLinks.vue`, `SignInSettings.vue`,
  `provider.ts` and five languages.
- [x] Guide, changelog, known gaps and decisions.

## Tests

`internal/auth/oidc_config_test.go`: IDs and order; each mistake names its variable and
never prints a value.

`internal/server/oidc_several_test.go`:

- A callback at the other provider's address answers `oidc-refused`, sends no code and
  uses the attempt up. So does another `iss`, or none if it was announced.
- A verified address at `partners` doesn't open an account with a password, a link or
  administrator rights. An invited one opens, for one of two at once.
- A link needs the password, the same session and an active account.
- Without a password one working link stays, also when both are removed at once.
- Only the chosen provider changes groups and administrators.

`internal/store/store_test.go`: old domains trust `main`, and old links and attempts stay.

`web/e2e/several-providers.spec.ts`: both buttons, link, remove, settings, and width and
accessibility at 320 pixels in English, German and Hebrew.

## Review Focus

1. An attempt that arrives at the other provider's address, or twice.
2. A session that ends between asking for a link and coming back.
3. Two links removed at the same moment without a password.
4. A verified address at the weaker provider, above all an administrator's.
5. A provider that is taken out of the settings while domains, groups or the last
   administrator depend on it.
