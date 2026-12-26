# Check with zeroauthy: implementation plan

**Spec:** [L3](../../designs/l3-openid-provider-check.md)

- [x] `compat/zeroauthy-seed.yaml`: one application, a verified and an unverified person with accounts here, and a verified one without.
- [x] `web/provider/`: sign in, sign out and in again, both refusals.
- [x] `compat/zeroauthy.sh`: start both servers, trust the certificate, run the browser, show both logs on failure.
- [x] CI job `provider`, picked by `scripts/ci-changes.sh`.
- [x] `docs/single-sign-on.md`, linked from the README.
