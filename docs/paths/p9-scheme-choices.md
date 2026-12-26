# P9: More choices for permission schemes

Issue: [#141](https://github.com/occupysaas/gidora/issues/141), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Choose which permission scheme new projects get.
- A person or group named in a custom field can hold a permission.

## Out of scope

- Different permissions for each issue type.

## Code areas

- `internal/schemes`, `internal/access`
- `web/src/permissions`

## Decisions needed

- Whether this also applies to security levels.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p9-scheme-choices.md`.
3. Work on a branch named `p9-scheme-choices`. The pull request says `Closes #141`.
