# K5: Security policy for 1.0.0

Issue: [#307](https://github.com/occupysaas/gidora/issues/307), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** K, Security
- **Size:** Small
- **Needs:** [K1](k1-sign-in-limits.md), [K2](k2-review-access.md), [K3](k3-review-outside-content.md), [K4](k4-secure-releases.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Close or decide the open tickets with the label security.
- SECURITY.md with private reporting, supported versions and response times.
- Remove the warnings that say not to use Gidora for sensitive data.

## Out of scope

- A paid review.

## Code areas

- `SECURITY.md`
- `README.md`

## Decisions needed

- Which versions get fixes, and for how long.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/k5-security-policy.md`.
3. Work on a branch named `k5-security-policy`. The pull request says `Closes #307`.
