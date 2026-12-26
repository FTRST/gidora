# W2: Create and edit forms

Issue: [#7](https://github.com/occupysaas/gidora/issues/7)

## Decisions

**Editor library: ProseMirror,** used directly. All its packages are MIT and
none has a paid version. Tiptap is built on it and is easier to start with, but
some of its extensions are paid, so it's too easy to pick a wrong one.

**One form for creating and editing.** Project, type and summary come first, the
rest is below. "Create issue" is in the header of every page. It suggests the
project of the issue on screen, or else the last one used, and opens the new
issue. "Edit all" on the issue page sends only the fields that changed, so
changes by others to other fields survive.

**The editor keeps what it doesn't know.** A table, a mention or an unknown
attribute goes through the editor unchanged, and unknown content shows as a
placeholder that can be moved or deleted. A document is read-only only if its
structure is broken. See `web/src/richtext/schema.ts`.

**Typing marks still works:** `**bold**`, `- list`, `# heading` and the others
from W1 turn into formatting while typing.

**Errors stand at their field.** The browser checks what it can. For what the
server refuses, the page says so in the person's language, because the server's
messages are in English.

**Unsaved changes:** closing a form, going to another page and closing the tab
ask first. Pages use `useUnsaved` for this.

## Left for later

- Creating a project from the web app (P1).
- Asking the server for people by name in projects with very many members.
- Tables and mentions in the editor.
