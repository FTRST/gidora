# K2: Review who can see and change what

[Issue 304](https://github.com/occupysaas/gidora/issues/304)

## How

A script called all 647 operations of the contract on a real server with made-up data:

1. **As a stranger.** Everything asks for signing in, except signing in itself, links from
   emails, the notice on the sign-in page and the server's name and version.
2. **As someone who can't see a project.** It asked for each of its things and then for the same
   with IDs of nothing. Both answers have to be the same. That was 366 pairs with simple
   requests and 180 with complete ones, such as moving an own issue under a hidden epic.
   The second kind also ran as the administrator of another project.
3. **As a member of a project with an issue that a security level hides.** All that they can
   read had to be the same before and after hidden issues were added: lists, counts, reports,
   sprints, versions and searches. Then again hidden against missing, in 182 pairs.
4. **As a member with the operations of server administrators.** None could be used, except
   for reading what everyone may, such as the names of roles.

After each round the hidden things had to be unchanged.

## What came out

Nothing hidden was shown or changed, and there was no server error. Two answers are different
on purpose:

- Administrators of a project see how much space all its files take, with those of issues they
  can't see. They need it to stay under the limit.
- A stranger who calls the operations for a program's webhooks is told to use a program's token.

So there are no tickets with the label security from this.

## Decisions

**These checks run for every new operation by themselves.** `every_operation_test.go` reads the
contract. A new operation that a stranger can use fails it until it is listed there, and so does
a new kind of ID, until the test knows what it names. Complete requests can't be made up
from the contract, so the test has a list of them, and a new way to name another project's thing
belongs there.

**Other tests stay responsible for the rest:** `TestOAuthScopes` for programs,
`TestAdministrativeWrites` for the log, `TestIssueVisibilitySQL` and `TestCommentVisibilitySQL` for
new queries, and the tests of notifications, emails and webhooks for people who lose
access.

## Limits

- Times to answer weren't compared. Someone who measures them might tell hidden from missing.
- IDs are numbers in a row, so gaps show that something exists, but not what.
