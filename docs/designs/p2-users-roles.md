# P2: Users and roles

Issue: [#21](https://github.com/occupysaas/gidora/issues/21)

## Decisions

Each membership has one role. Administrators manage the project and its people.
They and Members can change issues. Viewers can only read. The lead always has
Administrator. Server administrators can work in every project.

Changes lock the project before checking access. Membership and lead changes
take the same lock. Account changes that could remove the last administrator
run one at a time.

People lists active and inactive accounts for server administrators. Project
administrators can choose people they already see or enter a known account ID.

Creating a user through the published API leaves sign-in disabled until an
administrator issues a link. The People page creates the account and link
together. A link lasts seven days, travels in the fragment and replaces any
earlier link. Only its hash is stored.

## Left for later

- Sending links by email.
- Custom roles and permission schemes.
