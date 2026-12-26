# OpenID pages implementation plan

[Design](../../designs/l2-openid-pages.md)

- [x] Add internal/server/oidc_link_test.go, web/mock/server.test.ts examples
  and web/e2e/oidc.spec.ts. Assert 403 for tokens and non-admin changes,
  no subject, password required, other sessions ended, safe retry and focus.
- [x] In api/overlay.json add getOidcLink (name, linked, hasPassword),
  unlinkOidc (current), unlinkPersonOidc and Person.oidcLinked. Register in
  internal/server/server.go. Implement in internal/auth/oidc_link.go using
  people.go, password.go and handlers.go for accounts and password checks.
- [x] Extend web/mock/{contract,data,handlers,server}.ts and web/src/api/client.ts
  with web/src/api/oidc.ts. Include the overlay in Dockerfile and .dockerignore.
  Exercise a redirect as Mei with the provider enabled.
- [x] Update web/src/pages/{SignInPage,AccountPage}.vue, web/src/account/OidcLink.vue,
  web/src/people/PeoplePage.vue and web/src/locales/{en,de,fr,pt-BR,he}.json.
  Use web/src/ui/AppButton.vue for links and web/src/stores/session.ts for retries.
  Check all six errors and fallback, dialog validation, width and axe.
- [x] Update README.md, CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Run formatting, vet, type, UI and locale checks and both builds. Tests run in CI.

## Review Focus

- Unknown or repeated error, external return, query and fragment, slow provider.
- Missing or unusable hash, wrong password, reset or callback during removal.
- Changed issuer, missing link, administrator targeting themselves, stale sessions.
- Long mixed-direction names and focus after the trigger disappears.
