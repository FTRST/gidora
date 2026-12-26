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
| JQL | [Q1](../designs/q1-jql-parser.md) lists the fields and operators. Only assignee and reporter take `currentUser()`. History, custom fields and other functions return errors. | Search starts with the issue fields Gidora has. |
| JQL limits | Up to 10,000 Unicode characters, 50 nested parentheses or negations combined and 1,000 values per list. Errors count lines and columns from one. | Bound the work of parsing and point to the character that needs fixing. |
| JQL values | In quotes a backslash escapes the next character. Quote reserved words and special punctuation. Unquoted numbers keep their digits. | Preserve literal text and large IDs. |
| JQL dates | Accept `YYYY-MM-DD` or `YYYY/MM/DD` with optional ` HH:mm`, or a signed or unsigned integer followed by `w`, `d`, `h` or `m`. | Catch invalid dates before search and let Q2 apply the time zone. |
| JQL empty values | `NULL` means `EMPTY`. Fields that support both equality and empty checks also accept `= EMPTY` and `!= EMPTY`. Lists require concrete values. | Keep missing values distinct from quoted text. |
| JQL sorting | Sort by any listed field except `text`. An omitted direction means ascending. | `text` searches two fields and has no single sort value. |
| JQL printing | Use canonical field names, word operators for logic, explicit directions and double quotes for strings and calendar dates. | Give equivalent spellings one form. The printed query can be longer than the input. |
| Search and count | Empty JQL matches all visible issues. Count is exact. | One organization per server and one database for reads and writes. |
| Search fields | Without fields, return only issue IDs. Requested fields and expansions follow `getIssue`. Ignore reconciliation, archive and fail-fast options. | Reads see committed writes. There are no archived projects or optional field loaders. |
| Search pages | Default 50, minimum 1, maximum 200. A token works for the same viewer and exact JQL until restart. Changes to the last issue can move or remove the page boundary. | Sign the last visible ID and query time with a key held in memory. |
| Search order | Newest first by default. Empty values last either way. Break ties by descending issue ID. Key ranges and sorting use issue ID. | IDs are unique across projects and survive key changes. |
| JQL field order | Higher priorities compare greater. Sort other choices, projects and people by stored ID, categories by status, labels in stored array order and descriptions by plain text. | Stable across interface languages. |
| JQL projects | Match visible ID, then current or former key, then name ignoring case. The lowest visible ID breaks a name tie. | Names can repeat. Hidden and missing references give the same error. |
| JQL people | Accept `currentUser()` and exact account IDs for yourself, members of visible projects and people named on visible issues. | There is no shared rule for display name lookups yet. |
| JQL text | Match all whole words in any order, ignoring case. Words can span the summary and description. Percent, underscore and backslash are literal. Labels match exactly. | Avoid language-specific stemming and wildcard syntax. |
| JQL missing values | Empty label lists and descriptions without text count as missing. Negative comparisons skip missing values. | Keep empty checks explicit. |
| JQL dates | Use UTC, midnight for dates alone, and discard time for due dates. Relative dates use the first page's clock and must fit a Go duration. | Keep page boundaries consistent until user time zones exist. |
| JQL parse | Parse 1 to 100 queries. Syntax errors return 400 with a position. Check values by default, give warnings for `warn` and skip lookups for `none`. Report `!~` as `~=` in the tree. | Bound batch work and use the contract's operator spelling. |
| Search limits | A statement taking over five seconds returns 503. | Keep hard searches from holding the database. |
