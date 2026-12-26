# Compatibility decisions

What Gidora does where the public sources leave a choice, or where it differs
from them on purpose. Newest last.

| Operation | Gidora | Why |
| --- | --- | --- |
| All | A 401 has no `WWW-Authenticate` header. | Browsers would show their own sign-in window over the web app. |
| All | Nothing can be read without signing in, except server information. | One organization per server, private by default. |
| `getServerInfo` | `deploymentType` is `Cloud`; the version is Gidora's own. | Clients use the type to choose which API to speak. |
| `getProject`, `searchProjects` | `description`, `lead` and `issueTypes` are always included, whatever `expand` says. | Simpler, and extra fields do no harm. |
| `searchProjects` | No match gives an empty page, not 404. | An empty result isn't an error. |
| `searchProjects` | `orderBy` accepts `key`, `name` and `owner`; `propertyQuery` is refused. | The rest needs features that don't exist yet. |
| `createProject` | Without `leadAccountId`, the lead is whoever creates the project. | A sensible default. |
| `createProject`, `updateProject` | Only software projects. Templates, schemes, categories, avatars and the default assignee are ignored. | They don't exist in Gidora. |
| `deleteProject` | By default the project goes to a trash that only the database shows. Its key can be used again at once. `enableUndo=false` deletes for good. | Restoring has no public operation. |
| User details | `emailAddress` appears only in your own details, until A2 decides. | Private by default. |
| `createIssue`, `editIssue` | Fields that Gidora doesn't have, such as custom fields, `parent` and `timetracking`, are refused with a message for that field. | Dropping them silently would lose data. |
| `createIssue` | `issuetype` is required; `priority` is Medium if left out. | As the create metadata says. |
| `createIssue` | `transition`, `properties` and `historyMetadata` are ignored. | They don't exist yet. B2 adds transitions. |
| `createIssue`, `editIssue`, `assignIssue` | Assigning to `-1`, the default assignee, leaves the issue unassigned. | Projects have no default assignee. |
| `createIssue`, `editIssue` | Only administrators can choose the `reporter`. | It is for imports. Everyone else reports as themselves. |
| `deleteIssue` | Administrators and the project lead can delete. Others who can see the issue get 403. | Deleting can't be undone. P2 adds roles. |
| `getIssue` | `expand` and `properties` are ignored. | They need features that don't exist yet. |
| Rich text | Any kind of content is accepted and returned unchanged. The web app will show a placeholder for kinds it doesn't know. | Nothing is lost for other clients. |
| Rich text | Links may use `http`, `https`, `mailto` or `tel`, or point within the site. | Others could run a script when clicked. |
| `updateProject` | A former key of a project keeps working for the project and its issues, and no other project can take it. Answers contain the new key. Moving the project to the trash frees its former keys. | As documented for Jira. Old links must not break. |
| `createBoard`, `deleteBoard` | Neither route is registered. Every project has one Kanban board for its lifetime. | A separate operation could leave a project with two boards or none. |
| `getBoard`, `getAllBoards` | The board follows the project's name, location and visibility. `includePrivate` never changes access. | There are no personal boards or separate board permissions. |
| `getAllBoards` | Sort by name, then board ID. Match names by substring without case. Pages default to 50 and stop at 100. A filter ID matches nothing. Location filters apply together, before negation. | Stable pages, with no saved filters yet. |
| `getConfiguration` | Each status has one column in status order, without limits, estimation or ranking. | All projects share the same statuses. |
| `getIssuesForBoardJSIS` | Include all project issues in issue number order. The token is the last number returned. Refuse `startAt`. Pages default to 50 and accept positive sizes up to 100. | Deletions do not shift later pages. B2 adds ranking. |
| `getIssuesForBoardJSIS` | Refuse `jql` even when empty. Ignore `validateQuery` and `reconcileIssues`. | Search comes in Q2. Reads already use the current database. |
| Board reads | Ignore `expand`. Issue fields follow `getIssue`, including all fields by default. | Share one issue format until expansions are available. |
| JQL | [Q1](../designs/q1-jql-parser.md) lists the fields and operators. Only assignee and reporter take `currentUser()`. History, custom fields and other functions return errors. | Search starts with the issue fields Gidora has. |
| JQL limits | Up to 10,000 Unicode characters, 50 nested parentheses or negations combined and 1,000 values per list. Errors count lines and columns from one. | Bound the work of parsing and point to the character that needs fixing. |
| JQL values | In quotes a backslash escapes the next character. Quote reserved words and special punctuation. Unquoted numbers keep their digits. | Preserve literal text and large IDs. |
| JQL dates | Accept `YYYY-MM-DD` or `YYYY/MM/DD` with optional ` HH:mm`, or a signed or unsigned integer followed by `w`, `d`, `h` or `m`. | Catch invalid dates before search and let Q2 apply the time zone. |
| JQL empty values | `NULL` means `EMPTY`. Fields that support both equality and empty checks also accept `= EMPTY` and `!= EMPTY`. Lists require concrete values. | Keep missing values distinct from quoted text. |
| JQL sorting | Sort by any listed field except `text`. An omitted direction means ascending. | `text` searches two fields and has no single sort value. |
| JQL printing | Use canonical field names, word operators for logic, explicit directions and double quotes for strings and calendar dates. | Give equivalent spellings one form. The printed query can be longer than the input. |
