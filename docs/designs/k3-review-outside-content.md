# K3: Review content that comes from outside

[Issue 305](https://github.com/occupysaas/gidora/issues/305)

## How

- A script sent hostile input to the operations of the contract on a real server: wrong types, huge
  numbers and texts, broken Unicode, zero characters, deep nesting and broken JSON, in every
  part of the address and the body. Each run had 27,000 requests, five at a time. It left out live
  notifications, sessions, passwords, language, API tokens and sign-in providers' pages.
- I read every place that reads a body or a file, and every place where the server itself
  connects to an address.

## Found and fixed

| Problem | Now |
| --- | --- |
| A very large ID of an issue type in its properties caused a server error | Not found |
| Deleting an issue type locked accounts and projects in another order than the rest, so requests at the same moment could block each other | The same order. If PostgreSQL still has to end one of two requests, the answer is 409 and says to try again |
| Someone could keep connections open by sending a body very slowly | A body has 30 seconds, and one more for each kilobyte that arrives. Working and answering have 5 minutes, files more by their size |
| The command `gidora import-jira` connected to any address, also inside the server's own network | Only public addresses, as for webhooks. With a proxy, the proxy decides for the site. Imports in the web app also refuse a few more special addresses |

The last one mattered little: whoever runs the command is on the server already, and the web app only took
`atlassian.net` sites at public addresses.

## Fine already

- **Size:** JSON has a limit of 1 MiB, files their own, and answers from Jira, storage and providers are
  read up to a limit.
- **Files:** shown only as pictures of four known kinds, with a policy that runs nothing. Everything
  else is a download. Previews count the memory that a picture needs before decoding it.
- **ZIP lists:** only the directory is read, at most 1,000 entries and 1 MiB. Nothing is unpacked.
- **Rich text:** at most 50 levels, and links only to safe kinds of addresses.
- **JQL:** limits for length, depth and lists. Values never become part of SQL.
- **Webhooks and alerts on devices** connect only to public addresses, or to networks that whoever runs
  the server opened. The address is checked when connecting, so a name that changes
  doesn't help. Redirects aren't followed.

## Tests with random input

JQL, rich text, pictures and ZIP lists have them, because Gidora itself reads these formats. Their
examples run for every pull request. The workflow `security` searches for new ones for 5
minutes each, weekly and when started by hand. It isn't a required check, because
what it finds depends on luck and on the computer.

`TestHostileInput` sends some of the hostile input to every operation, also to later ones.

## Limits

- The providers for signing in and the storage may be in the own network, since
  whoever runs the server chooses them.
- One account can still send many requests. A proxy can limit that.
