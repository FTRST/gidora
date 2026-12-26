# A2: Users and groups API

Issue: [#20](https://github.com/occupysaas/gidora/issues/20)

## Decisions

**Who can see whom.** Administrators see everyone. Other people see themselves
and everyone they share a project with as members. Anyone else answers like a
person who doesn't exist. The database function `visible_users` is the one place
that knows this. Every operation that lists people or looks one up must use it.
Names inside a project or an issue, such as the lead or the reporter, stay
visible to whoever can see that project or issue.

**Email addresses** appear only to the person themselves and to administrators.
`auth.User.API` decides this for every answer. Searching by address works only
for administrators, so nobody else can test whether an address has an account.

**Who can be assigned:** the active members of the project. The database function
`assignable_users` is used both for the list and for checking an issue, so they
can't disagree. Before this, an administrator who isn't a member could be
assigned too. That would now show members someone they can't see. Issues that are
already assigned that way keep their assignee.

**Groups** are two built-in ones that aren't stored: `gidora-users` for all
active people and `gidora-administrators`. Everyone can see that they exist.
Only administrators can list the members or see the groups of others.

**Search text is literal,** found anywhere in a name and in any case. People are
listed by name, and by account ID when names are the same, so pages don't
overlap.

## Left for later

- Creating and deactivating people, and roles: P2.
- `expand=groups` in `getCurrentUser`. `getUser` can do it.
- The web app still reads a project's members to offer assignees.
- The mock server has its own groups, and shows everyone to everyone.
