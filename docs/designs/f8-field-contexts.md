# F8: Different choices for each project

[Issue 147](https://github.com/occupysaas/gidora/issues/147) · [Plan](../superpowers/plans/2026-12-26-field-contexts.md)

## Why

One team picks a component from its shop, another from its warehouse. Today both see
one long list, and a field that only one project needs shows up in every form.

**Done means:** a server administrator gives a field other choices and another default
value for some projects or issue types, or limits it to them. Everyone else notices
nothing, and no value is lost.

## Decisions

**The published model.** A field has one or more *contexts*. Each is for all projects
or for some, for all issue types or for some, and has its own choices and default value.
Every field keeps the one it has: for everything, with the same ID and the same choices.

**Who wins.** A project's own context, and otherwise the one for all projects. If the
context that counts leaves out the issue type, **the field doesn't exist there**. It
doesn't fall back to the general one. That is how the published mapping operation
describes it.

**Overlap is refused**, as the published operations do: a project can be in one context
of a field, and only one context can be for all projects. Two unique keys in the database
enforce it. So nobody has to work out which of two rules counts.

**Limiting a field.** Its general context gets projects or issue types. The published
operations announced that they stop allowing this for the general context, because Jira
now has another way to put a field into a project. Gidora doesn't have that way, so it
goes on allowing it. The last context can't be deleted: a field that exists nowhere
belongs in the trash. "For all projects" is stored as a fact of its own. Otherwise a
context whose only project is deleted for good would suddenly apply everywhere.

### What happens to a value that no longer fits

| | |
|---|---|
| Delete it | Work is lost by a change that someone makes on another page |
| Refuse the change | One old issue would block the administrator |
| Refuse to save the issue | People can't repair the settings |
| **Keep it** | Something is stored that nobody could enter today |

Nothing is ever deleted. There are two cases:

- **The field exists, but the choice belongs to another context.** The issue shows it,
  like a disabled choice today. It can stay or be replaced, but not chosen again.
- **The field doesn't exist for the issue any more.** Then the value is hidden everywhere:
  on the page, in the API (`null`), in searches, sorting and sums, and it grants no
  permission. It is back as soon as the field is.

Other fields can always be saved. The history keeps showing old changes, because they
happened. A request that changes the type and a field together needs a field that exists for
both types: the form of the old type allows it, and the new type keeps it. Otherwise someone
would enter something that disappears at once.

**Deleting a context** keeps the choices that issues have and drops the others. Kept
choices belong to no context: issues show them, and nobody can choose them.

**Privacy.** Choices were visible to everyone who is signed in. Now the choices of a
context for some projects are known only to people who see one of these projects, who see
an issue with the choice, or who administer the server. Everyone else gets the same answer as for a
choice that doesn't exist, in searches, suggestions and by ID.

**Search.** A name finds the choices with that name in every context the person knows. An
ID finds one, and wins over names. EMPTY follows what people see.

**Default values** go into a new issue if the request leaves the field out, also when the
create form doesn't have the field. An explicit `null` keeps it empty. They count for
required fields, and actions of the first move come after them. Forms start with them.
Imported issues get none, since they already say what they say.

- They are stored as text in the form that [actions](s9-actions-after-moves.md) use.
- Deleting a choice takes it out of the default value. Refusing would only send the
  administrator to another page for the same result. While a choice is disabled, it isn't used.
- People fields have none. A person would have to belong to every project.
- The published operations can also set one for a single issue type of a context. That
  needs a second kind of overlap rule, so it is refused. A context for that type does it.

**Workflow actions** may name a choice from any context. In a project where it doesn't
fit, the action is skipped, like others that no longer fit. A context can't be deleted
while an action names one of its choices.

**Estimates** are off in a project where the field doesn't exist. **An import** only uses
a field that exists for all types of the new project, and otherwise adds another one, as
it does when the kind differs. Saved columns stay and are empty.

**One request for the page.** Name, projects, types and default value belong together. The
published operations would need up to five requests, and a failure in between would leave
something nobody wanted. So the web app has its own operation that saves all four. Both
go through the same code.

**Speed.** Reads check in SQL whether a field exists for an issue, in the same query. Most
fields exist everywhere. They cost one lookup in a small list that is read once.

## What changes

- Two tables, `field_contexts` and `field_context_projects`, and a context for each choice.
- `internal/fields/contexts.go` has the operations, and `where.go` says where a field exists.
- Forms, saving, actions, search, estimates and the import ask it.
- A page for each field in the web app: its projects, issue types and default value, and a button for different settings.
  The page of choices is the same, for one context.

## Tests

Overlap, each operation, privacy of choices, values that stop fitting and come back,
defaults, search, a changed issue type, the trash and the import. In the browser two
projects with different forms, a kept value, and three languages at 320 pixels.

## Left for later

- Default values for people, for single issue types, and "today".
- Copying the choices of another context, and replacing a choice on all issues.
- Different names or descriptions of a field.
