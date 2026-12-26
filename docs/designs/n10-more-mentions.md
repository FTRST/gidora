# N10 Mention groups, and mentions in custom fields

[Issue 153](https://github.com/occupysaas/gidora/issues/153)

## Why

A question for a team shouldn't need the name of each member. And people write
to each other in the text fields that administrators add, as they do in the
description.

## Decisions

### Groups

- **Saved as the same `mention` node**, with the group's ID and its name at that
  time. The server looks the ID up to tell a group from a person. Both kinds of ID
  are random. The API description doesn't say how a group is mentioned, so this is
  Gidora's own choice. A client that doesn't know the ID shows the saved name.
- **A group can be mentioned in the projects where it has a role.** The project's
  page already shows its members those groups and who is there through them, so
  a mention gives nothing away. Whoever may write the text may mention the group.
  There is no new permission.
- `gidora-users` can't be mentioned. That would be mentioning everyone.
- **Who hears of it:** the people who are in the group at that moment and can see
  the issue, and the comment if it is limited. Their notification is a mention,
  and their own settings for mentions apply. Someone who joins the group later
  hears nothing of old mentions.
- **A mention tells at most 50 people.** When more members than that can see the
  issue, the list shows the group as too large and it can't be chosen. If such a
  mention arrives anyway, through the API or an import, the text is saved and
  nobody is told. That is what happens today with a person who can't see the
  issue.
- **A group mention starts no watches.** The list of watchers would show who is
  in the group, and one comment would make 50 people watch.
- Someone who is mentioned by name and through a group gets one notification.
- Only a mention that the text didn't have before counts, as for people.
- The web app asks for the current names of mentioned groups in one request. A
  group that was deleted keeps its saved name and tells nobody.
- In the list, groups come after people and are marked as groups.

### Fields that administrators add

- Long text fields get the same list and the same rules as the description, for
  people and for groups, when an issue is created and when it is edited.
- The notification is a mention, as for the description. It doesn't name the
  field.
- People who are mentioned by name start watching under the rules of
  [N1](n1-watching.md).
- A field that a screen hides still counts, because screens only change forms.
- The Jira import tells nobody, as with descriptions.

## What changes

One operation of our own finds the groups that a text can mention, with those
that are too large. `notifications.Send` learns groups, and the issue code passes
on the mentions of long text fields. The editor's list, and the names that
readers see. A row in `docs/compat/decisions.md`. No migration.

## Tests

For groups: members with and without access, a limited comment, people who turned
mentions off, someone mentioned both ways, a group at the limit and over it,
`gidora-users`, a group without a role in the project, a deleted and a renamed
group, edits, and that nobody starts watching. For fields: creating and editing,
several fields in one change, and a hidden field. The list with keys, a screen
reader and both directions.

## Left for later

Mentioning everyone. Groups that reach a project only through a permission scheme
or a security level. Choosing group mentions apart from other mentions in the
notification settings.
