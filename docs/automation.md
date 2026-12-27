# Automation rules

A rule changes issues by itself: "what arrives with the label `urgent` goes to Mei". It has an event,
a condition in JQL if you like, and up to ten actions.

People who can administer a project manage its rules. There is no page for them yet, so this needs the API
and an access token from the account page.

> **A rule acts for the person who last saved it, and can do no more than this person.** The history
> shows this person, and says that it was a rule. Only people who administer the project see which one.

## Set one up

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

Only what the rule's person can see counts. Changes to many issues at once, such as closing a
sprint, and the import from Jira start no rules. The condition is about the issue as it is when the rule runs, usually a
few seconds later.

## Actions

| Rule | Parameters |
|---|---|
| `system:update-field` | `field`, `mode` (`replace` or `append`) and `value`, as in [actions after moves](designs/s9-actions-after-moves.md) |
| `system:change-assignee` | `type`: `to-selected-user` with `accountId`, or `to-unassigned` |
| `gidora:move` | `statusId`: makes the first move to this status that the person can make |
| `gidora:comment` | `text`: a comment for everyone who can see the issue |

They run in this order, and all or none: if one fails, those before it are undone. Each needs the
permission that the person would need by hand, for the whole project and not only as reporter or
assignee. Required fields and the conditions of moves apply too.

## What a rule did

`GET …/rule/1/runs` lists the last 100 runs for issues that you can see. With a `problem`, nothing
was changed, and `action` says which one went wrong, counted from 1.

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
