# Groups from the identity provider: implementation plan

**Spec:** [L5](../../designs/l5-openid-groups.md)

- [x] Migration: `provider_groups (provider_group, group_id)` and
  `sign_in_settings.administrator_groups`.
- [x] Contract: `SignInSettings` and `SignInChange` get `groups` and
  `administratorGroups`, optional in the change. `ManagedGroup` gets `managed`.
- [x] `internal/auth/provider_groups.go`: `groupNames(claim)` reads the claim,
  `(*openID).followGroups(ctx, tx, id, person)` returns how long the session lasts,
  and `(*openID).mapGroups(ctx, tx, change)` saves mappings.
- [x] `startSession` takes the lifetime from `identify` and repeats after a deadlock.
- [x] `internal/users/groups.go`: refuse changes by hand after locking the group.
- [x] `GIDORA_OIDC_GROUPS_CLAIM` and `GIDORA_OIDC_SCOPES` in `cmd/gidora`,
  `compose.yaml` and the guide.
- [x] `SignInSettings.vue`, `ManagedBy.vue`, `GroupsPage.vue`, `GroupPage.vue`,
  five languages and the mock server.
- [x] Changelog, decisions and known gaps.

## Tests

`internal/server/oidc_groups_test.go`:

- After signing in with `["Team A"]`, a mapped group has the person and its role
  opens the project. After `[]` the project answers 404.
- A missing claim, a number and a mixed list leave the groups as they are.
- `"team a"` doesn't match `Team A`. One text works like a list with one name.
- Adding or removing by hand answers 400 while mapped, and works after unmapping,
  when the members are still there.
- With administrator groups the flag follows the claim. The last administrator who can
  sign in keeps it, also when two sign in at once.
- Sessions from the provider end within 12 hours while something is mapped.

`web/e2e/provider-groups.spec.ts`: map, refuse half a mapping, save, remove; managed
groups have no buttons to change people; width and accessibility.

## Review Focus

1. A provider that stops sending the claim, or sends it as something else.
2. Two administrators signing in at once, both without the group.
3. Someone added by hand at the moment when the group is mapped.
4. A sign-in and a change in a project that wait for each other's groups.
5. A server that no longer has a provider but still has mappings.
