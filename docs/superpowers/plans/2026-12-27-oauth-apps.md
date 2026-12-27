# H3 OAuth

1. In internal/server/oauth_test.go cover denied registration, PKCE,
   replay, permission loss and every method and path in api/openapi.json.
   In web/e2e/oauth.spec.ts check consent and administration in three locales.
2. Extend api/overlay.json and api/extract.mjs. Generate types. Classify
   writes in internal/server/administration_test.go.
3. Add oauth_apps.sql under internal/store/migrations with safe audit
   projections. Wire OAuthRoutes in internal/server/server.go, cleanup in
   cmd/gidora/main.go and endAccess in internal/auth/people.go.
4. In internal/auth/oauth_apps.go handle session registration and grants.
   In oauth.go validate consent, exchange forms and revoke. Check Bearer
   scopes in auth.go with oauth_scopes.go before passing the user on.
5. Add web/src/account/Programs.vue and Consent.vue, router.ts, AccountPage.vue,
   translations, web/mock/oauth.ts and examples in web/mock/server.test.ts.
   Document requests in docs/oauth.md. Check generation, builds and vet.

## Review Focus

Duplicate parameters, zero bytes, loopback lookalikes, concurrent exchanges,
scope escalation, stale consent, deactivation, missing scope decisions,
secrets in logs and long RTL addresses.
