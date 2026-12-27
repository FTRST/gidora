# K4: Safer settings, builds and releases

Issue: [#306](https://github.com/occupysaas/gidora/issues/306), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** K, Security
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Review headers, cookies, the default settings and the container image.
- Check dependencies for known problems in CI, and say how fast they are updated.
- Releases can be verified, and the guide says how.
- Say how to run Gidora safely on the internet: proxy, HTTPS, backups and secrets.

## Out of scope

- Certifications.

## Code areas

- `.github`
- `Dockerfile`
- `docs`

## Decisions needed

- What in CI stops a merge, and what only warns.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/k4-secure-releases.md`.
3. Work on a branch named `k4-secure-releases`. The pull request says `Closes #306`.
