# H5: Which kinds of apps are possible

Issue: [#212](https://github.com/occupysaas/gidora/issues/212), part of [#40](https://github.com/occupysaas/gidora/issues/40)

- **Track:** H, Webhooks and apps
- **Size:** Medium
- **Needs:** [H3](h3-oauth-apps.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A written study, no code: what programs outside Gidora can do through documented interfaces, what they can't, and what it would take to show an app's own content on a page.
- Say for each kind of app what is safe, what the clean-room rules allow, and what isn't worth it.
- End with a list of new roadmap items for the maintainer to decide on.

## Out of scope

- Building any of it.

## Code areas

- `docs/designs`

## Decisions needed

- Whether apps can show pages inside Gidora at all.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h5-app-study.md`.
3. Work on a branch named `h5-app-study`. The pull request says `Closes #212`.
