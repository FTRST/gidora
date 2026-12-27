# Automation rules

A rule changes issues by itself: "what arrives with the label `urgent` goes to Mei". It has an event,
a JQL condition (required for schedules), and up to ten actions.

People who can administer a project manage its rules. The page of the project has a link to them.

> **A rule acts for the person who last saved it, and can do no more than this person.** The history
> shows this person, and says that it was a rule. Only people who administer the project see which one.

## Set one up

1. Choose **Add rule**. Give it a name, choose when it acts, and add its actions. They run in the order of the list.
2. The rule is saved turned off. Try it on an issue: the page says what it would change, or what goes wrong.
   For a schedule, try the query instead. Nothing is saved or sent.
3. Turn it on.

Editing a rule that is on counts as soon as you save. If someone else saved it in between, what you typed
stays, and you see what they saved. A condition that names something you can't see isn't shown to you.

## With the API

This needs an access token from the account page.

```bash
curl -u you@example.com:TOKEN https://gidora.example.com/rest/gidora/1/project/DEMO/rule \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "Urgent issues go to Mei",
    "event": "created",
    "jql": "labels = urgent",
    "active": false,
    "actions": [
      {"ruleKey": "system:change-assignee", "parameters": {"type": "to-selected-user", "accountId": "MEI"}},
      {"ruleKey": "gidora:comment", "parameters": {"text": "This is urgent."}}
    ]
  }'
```

`GET /rest/gidora/1/project/DEMO/rule-fields` lists the fields that a rule can set, with the choices of the
project.

The answer has the `id`. Then try it with an issue. This says whether the condition matches, what would
change and what goes wrong, and changes nothing:

```bash
curl -u you@example.com:TOKEN https://gidora.example.com/rest/gidora/1/project/DEMO/rule/1/try \
  -H 'Content-Type: application/json' -d '{"issue": "DEMO-7"}'
```

Turn it on with the `version` that you have seen:

```bash
curl -u you@example.com:TOKEN -X PUT https://gidora.example.com/rest/gidora/1/project/DEMO/rule/1 \
  -H 'Content-Type: application/json' -d '{"version": 1, "active": true}'
```

`GET` lists rules, `PUT` with only what changes changes one, and `DELETE` removes one with its log. If someone
else saved the rule in between, `PUT` answers 409: load it again.

**Saving a rule of someone else, or turning it on, makes it yours.** From then on it acts for you. The answer
says so with `takenOver`. Turning a rule off changes nothing about that.

## Events

| Event | When |
|---|---|
| `created` | An issue is new |
| `changed` | Something in the history of an issue changed, its status too |
| `moved` | The status is another one |
| `commented` | A new comment |
| `scheduled` | The chosen time on each selected day |

Only what the rule's person can see counts. Changes to many issues at once, such as closing a
sprint, and the import from Jira start no rules. The condition is about the issue as it is when the rule runs, usually a
few seconds later.

## Schedules

Choose **On a schedule** and leave all days selected for a daily rule. Pick a time
in steps of 15 minutes. Check the time zone before saving. Other project administrators
can see it. It stays with the rule when someone else takes over.

For example, use these properties with the name and actions above to remind people
on Mondays and Fridays. Choose **Tell people** to send a reminder.

```json
{
  "event": "scheduled",
  "schedule": { "days": ["monday", "friday"], "time": "09:15", "timeZone": "Europe/Berlin" },
  "jql": "labels = urgent ORDER BY updated ASC"
}
```

Try it with `{}` at the same trial address. You get the number of matches you can
see and the first five keys. No actions run. Turn the rule on to see `nextRun`.
If the clock skips the time, the rule runs as soon as possible. If the time comes
twice, only the first counts. After a stop, missed times count as one.

Each time, the rule takes up to 100 matches in this project. Without an order in JQL,
it takes the least recently updated first, then the lowest ID. The log warns about
the limit on the last selected issue if you can see all the first 101 matches.
The rule checks each issue again before acting. Each has its own log entry and
counts separately towards ten failures in a row. After a restart only unfinished
issues remain. Saving or turning off the rule cancels the rest.

## Actions

| Rule | Parameters |
|---|---|
| `system:update-field` | `field`, `mode` (`replace` or `append`) and `value`, as in [actions after moves](designs/s9-actions-after-moves.md) |
| `system:change-assignee` | `type`: `to-selected-user` with `accountId`, or `to-unassigned` |
| `gidora:move` | `statusId`: makes the first move to this status that the person can make |
| `gidora:comment` | `text`: a comment for everyone who can see the issue |
| `gidora:notify` | `recipients` and `text` |
| `gidora:request` | `url` and a write-only `secret` |

They run in this order, and all or none: if one fails, those before it are undone. Each needs the
permission that the person would need by hand, for the whole project and not only as reporter or
assignee. Required fields and the conditions of moves apply too.

## Tell people

A rule can send a message without changing the issue. Recipients see the rule name
and the project. Their notification settings apply, including their choices about
email. People who cannot see the issue get nothing. Access is checked again when
reading and before sending email.

```json
{
  "ruleKey": "gidora:notify",
  "parameters": {
    "recipients": "assignee,reporter,watchers",
    "text": "Please review {issue.key} while it is in {issue.status}. {issue.url}"
  }
}
```

Use a comma between recipients. You can include project members with
`user:accountId` and project groups with `group:groupId`, using their IDs.
Each person counts once per action, including the rule owner. A trial says
`notify` without revealing who watches the issue or how anyone set up notifications.

Use up to 1,000 characters of plain text. Braces are reserved for
`{issue.key}`, `{issue.summary}`, `{issue.status}` and `{issue.url}`.
Values are inserted once, as they stand at that step. Choose up to 100 people
per action. The project can address up to 1,000 people across actions in any hour.
Both limits apply before private settings and access checks. Going over either
limit fails the whole run.

## Send a web request

Only server administrators can save, try or enable a rule with this action.
Project administrators can see the host and turn the rule off or delete it.
Give the receiver a signing secret of 16 to 255 characters. The API never
returns it. Omit it on edit to keep it for the same address. Changing the
address requires a secret. Keep secrets out of the address where possible.
All server administrators can read it.

The receiver gets a signed JSON POST with `rule` (ID and name), `webhookEvent`
(the rule event), `timestamp` (milliseconds since the Unix epoch), `user` (the
rule owner) and `issue`. Like [webhooks](webhooks.md), each attempt reads the
issue with the owner's current rights. The same network restrictions, signature
and retry intervals apply. Use the identifier header to recognize repeats.
A trial lists only the destination `hosts`.

Saving, disabling or deleting the rule cancels waiting requests. Deleting the
issue or moving the project to the trash also cancels them. A request already
being sent may still arrive. Neither new action starts other rules.

## What a rule did

The page of a rule shows it, and `GET …/rule/1/runs` lists it: the last 100 runs for issues that you can see. A `problem` describes a failure and `action` gives its position from 1.
With `queued`, the changes have been saved and requests were queued for delivery.
A later entry with both `queued` and `problem` means delivery failed permanently.
This counts towards ten consecutive failures and leaves the saved changes in place.

The server turns a rule off when it can't work any more, and `stopped` says why:

| `stopped` | What to do |
|---|---|
| `account`, `access` | The person's account is off, or they can't see the project any more. Turn the rule on to take it over. |
| `permission` | The person lacks the permission in `problem`. Grant it, or take the rule over. |
| `invalidAction`, `invalidQuery` | Something that the rule names is gone. `problem` says what is wrong. |
| `failing` | Ten runs failed one after the other. The log has the reasons. |

Nobody gets a message about this yet, so look at the list now and then.

## Rules that start rules

What a rule does can start other rules. A rule never starts again in the chain that it began, and a chain has at
most three rules, so nothing runs forever.

If the server stops in the middle of a run, nothing is half done, and the run starts again
afterwards. If the server itself has a problem, it tries four more times within about 20 minutes. The
later events of this project wait for that.

A project can have 20 rules.
