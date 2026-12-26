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
| User details | `emailAddress` appears only to the person themselves and to administrators. | Private by default. |
| `createIssue`, `editIssue` | Fields that Gidora doesn't have, such as custom fields, `parent` and `timetracking`, are refused with a message for that field. | Dropping them silently would lose data. |
| `createIssue` | `issuetype` is required; `priority` is Medium if left out. | As the create metadata says. |
| `createIssue` | `transition`, `properties` and `historyMetadata` are ignored. | Status changes use a separate operation. |
| `createIssue`, `editIssue`, `assignIssue` | Assigning to `-1`, the default assignee, leaves the issue unassigned. | Projects have no default assignee. |
| `createIssue`, `editIssue` | Only administrators can choose the `reporter`. | It is for imports. Everyone else reports as themselves. |
| `deleteIssue` | Administrators and the project lead can delete. Others who can see the issue get 403. | Deleting can't be undone. P2 adds roles. |
| `getIssue` | `expand` and `properties` are ignored. | They need features that don't exist yet. |
| Rich text | Any kind of content is accepted and returned unchanged. The web app will show a placeholder for kinds it doesn't know. | Nothing is lost for other clients. |
| Rich text | Links may use `http`, `https`, `mailto` or `tel`, or point within the site. | Others could run a script when clicked. |
| `updateProject` | A former key of a project keeps working for the project and its issues, and no other project can take it. Answers contain the new key. Moving the project to the trash frees its former keys. | As documented for Jira. Old links must not break. |
| `getServerInfo` | A build that isn't a release has version `dev` and version numbers 0, 0, 0. A pre-release has the numbers of its release. | Clients expect three numbers. |
| `addComment`, `updateComment` | Anything but `body` is refused with a message for that field, above all `visibility`. | Dropping `visibility` silently would show a comment to too many people. |
| `addComment`, `updateComment` | A comment with only blank paragraphs is refused. | It says nothing. |
| `updateComment` | Only its author can edit a comment. Others who can see the issue get 403. `notifyUsers` and `overrideEditableFlag` are ignored. | Nobody should change what someone else said. Gidora sends no notifications. |
| `deleteComment` | The author and project administrators can delete. Others who can see the issue get 403. | Someone has to be able to remove what doesn't belong. |
| `getComments`, `getComment`, `addComment`, `updateComment` | `expand` is ignored, so there is no `renderedBody`. | Clients can show the rich text document. |
| `getComments`, `getChangeLogs` | At most 100 on a page. | The documented default is also 100. |
| Comments | Adding, editing or deleting one updates the issue's `updated` time, but isn't in its history. | The history is for fields. |
| `getChangeLogs` | Oldest first. `field` and `fieldId` are both the field's ID, such as `issuetype`. | One name for each field. |
| `getChangeLogs` | A changed description has no old and new text. | It would store every version of a long text. |
| `getChangeLogs` | Labels in another order aren't a change. Creating an issue isn't an entry. | Their order means nothing. The issue has its own `created` and `reporter`. |
| `createBoard`, `deleteBoard` | Neither route is registered. Every project has one Kanban board for its lifetime. | A separate operation could leave a project with two boards or none. |
| `getBoard`, `getAllBoards` | The board follows the project's name, location and visibility. `includePrivate` never changes access. | There are no personal boards or separate board permissions. |
| `getAllBoards` | Sort by name, then board ID. Match names by substring without case. Pages default to 50 and stop at 100. A filter ID matches nothing. Location filters apply together, before negation. | Stable pages, with no saved filters yet. |
| `getConfiguration` | Each status has one column, by position, without limits or estimation. There is no custom rank field. | All projects share the same statuses. |
| `getIssuesForBoardJSIS` | Include all project issues in rank order, then ID. New issues go last. The token is the last rank and ID as positive decimal integers separated by a dot. Refuse `startAt`. Pages default to 50 and accept positive sizes up to 100. | Deletions do not shift later pages. Concurrent moves can cross the page boundary. |
| `getIssuesForBoardJSIS` | Refuse `jql` even when empty. Ignore `validateQuery` and `reconcileIssues`. | Search comes in Q2. Reads already use the current database. |
| Board reads | Ignore `expand`. Issue fields follow `getIssue`, including all fields by default. | Share one issue format until expansions are available. |
| `getTransitions`, `doTransition` | Anyone who can edit can move to any other status. The transition ID and name are the target's. The current status is unavailable. A status in the Done category sets the Done resolution, and leaving the category clears it. There is no resolution date. | One workflow for all projects, with resolution derived from status. |
| `getTransitions` | Filter by exact transition ID. Expanding `transitions.fields` gives empty fields. The three boolean options leave the list in the order of the statuses. Refuse other options. | No screens, remote conditions or unavailable actions. |
| `doTransition` | Use only `transition.id` and ignore the rest of `transition`. Accept empty `fields` and `update`. Refuse edits in them, unknown options and unavailable targets with 400. Either value of `preferFieldAssociatedErrors` gives field errors. | Avoid losing edits. |
| `rankIssues` | Members can place 1–50 distinct issues by ID or key next to one other issue. Refuse custom rank fields, duplicates, self and visible cross-project moves with 400. Ranking leaves the update time alone. | One project order, independent of status and issue history. |
| `rankIssues` | Return 204 on success. Return 404 for a missing or hidden anchor or no visible matches. For a mixed batch, move the matches and return 207 with `entries` in input order, each with the supplied `issue` and numeric `status` (204 or 404). | The contract leaves the body open. Hidden and missing issues must look alike. |
| `getFields` | Lists exactly the fields that issues have, also `reporter`, which only administrators can set. `clauseNames`, `orderable` and `searchable` are left out. | They describe searching and sorting, which don't exist yet. |
| Issue types, statuses, priorities, resolutions | Icons, avatars, `scope`, `entityId` and `schemes` are left out. | They don't exist in Gidora. |
| `searchPriorities` | `priorityName` finds text anywhere in the name, in any case. `projectId` and `expand` are ignored. | Every project has the same priorities, and there are no priority schemes. |
| `searchResolutions` | The only resolution, Done, is the default. | Every finished issue gets it. |
| `getStatusCategories` | Always lists the three categories. | They are fixed, unlike statuses. |
| `getStatuses` | Lists every status to everyone who is signed in, by position. Names are unique ignoring case. | All projects share the statuses. A search by name must mean one status. |
| `getAllLabels` | Lists only labels of issues you can see, in alphabetical order. `query` finds text anywhere in a label, in any case. `scope` is ignored. | A label can reveal a private project. The meaning of `scope` isn't documented. |
| `getUser`, `findUsers`, `getAllUsers` | Administrators see everyone. Others see themselves and the people they share a project with as members. Anyone else is not found. | Private by default. |
| `getUser` | Without `accountId` the answer is 400. `username` and `key` don't work. `expand=groups` works for yourself and for administrators; other values are ignored. | Gidora has only account IDs. Who is an administrator is not for everyone. |
| User details | Avatars, locale, `applicationRoles` and the older `name` and `key` are left out. `timeZone` is always UTC. | They don't exist in Gidora. |
| `findUsers`, `findAssignableUsers` | `query` finds text anywhere in the name. It finds other people's email addresses only for administrators. Only active people are found, by name. | Otherwise anyone could test which addresses exist. |
| `findUsers` | `property` is refused, and `username` doesn't count as a search. | People have no properties or usernames. |
| `findUsers`, `findAssignableUsers`, `getAllUsers` | A page has at most 1000 people. | The answer has no room to say that a page was cut short. |
| `findAssignableUsers` | Lists the active members of the project, the same people that `createIssue`, `editIssue` and `assignIssue` accept. An administrator who isn't a member can't be assigned. An issue goes before `project` if both are sent. The other parameters are ignored. | Members couldn't see such an administrator. |
| Groups | There are two, `gidora-users` for all active people and `gidora-administrators`, with fixed IDs. They are built in and can't be changed. Everyone can see that they exist. | Enough until P2. |
| `getUsersFromGroup` | Only administrators can use it; others get 403. `includeInactiveUsers` changes nothing. | Who is in a group is private. Inactive people are in no group. |
| `bulkGetGroups` | Groups that match either `groupId` or `groupName` are listed. `accessType` and `applicationKey` are ignored. | There is only one product. |
| `findGroups` | `accountId` and `userName` are ignored. `header`, `html`, `labels`, `managedBy` and `usageType` are left out. At most 20 groups are listed. | Results must not reveal someone's groups. Clients can mark matches themselves. |
| Project roles | Administrator (1), Member (2) and Viewer (3) are fixed. Everyone signed in can list them. Project details and actors are visible to everyone who can see the project. | Membership is private to the project. |
| Project settings and deletion | Project administrators and server administrators may change or delete a project and manage its members. Only server administrators can create projects. | Project administrators manage one project. |
| Project lead | The lead must be an Administrator. Choosing a new active lead promotes them and leaves the former lead’s role alone. | A change of lead must not take away access. |
| Issue writes | Members and Administrators can create, edit, assign, move, rank, comment on and delete issues. Viewers can only read. Choosing another reporter still requires server administration. | The same rule covers all ordinary issue changes. |
| Project and issue writes | A hidden project gives 404, including when creating an issue. A visible project with insufficient rights gives 403, including on deletion. | Distinguish lack of permission from a missing object without disclosing private projects. |
| `searchProjects` | Action create lists projects where issues can be created. Edit lists projects whose settings can be changed. | Filter before paging. |
| `findAssignableUsers` and assignment | Only active Members and Administrators of the project. Existing assignments survive loss of access. | Preserve history without offering an ineligible assignee. |
| `addActorUsers`, `deleteActor` | Adding replaces the previous role. Removing the current role removes membership. Groups are refused. Actor lists include inactive people unless excluded. | One role per person and project. |
| Project members | PUT accepts a role by name. Omitting it keeps the existing role or adds a Member. A known account ID can be added without directory access. | Keep older clients working and avoid publishing the directory. |
| `createUser` | Send products (ignored), emailAddress and optionally displayName (default User). Passwords are refused. A server administrator issues a link separately. | There is one product and the person chooses their own password. |
| People | Server administrators can search names and email addresses including inactive accounts, in name and ID order, up to 100 per page. Invitations, account changes and links require a browser session. | API tokens must not be able to take over accounts. |
| Account changes | Keep one active server administrator. Deactivation revokes sessions, API tokens and password links permanently. Reactivation keeps the password, roles and issue history. | Avoid lockout and prevent old tokens working again. |
| Password links | Creation or reset returns a secret once. The browser puts it in a fragment. The latest link works once for seven days without signing in. | No email service yet. Fragments stay out of request logs. |
| Passwords | Use 12 to 128 Unicode characters. A reset ends all sessions. A change requires a session and current password and keeps only that session. Both invalidate links. | Let people change credentials without signing themselves out. |
| Project members | With mine=true the list contains only the caller’s membership. Server administrators need no membership. | Issue pages can check access without loading the entire project roster. |
| JQL | [Q1](../designs/q1-jql-parser.md) lists the fields and operators. Only assignee and reporter take `currentUser()`. History, custom fields and other functions return errors. | Search starts with the issue fields Gidora has. |
| JQL limits | Up to 10,000 Unicode characters, 50 nested parentheses or negations combined and 1,000 values per list. Errors count lines and columns from one. | Bound the work of parsing and point to the character that needs fixing. |
| JQL values | In quotes a backslash escapes the next character. Quote reserved words and special punctuation. Unquoted numbers keep their digits. | Preserve literal text and large IDs. |
| JQL dates | Accept `YYYY-MM-DD` or `YYYY/MM/DD` with optional ` HH:mm`, or a signed or unsigned integer followed by `w`, `d`, `h` or `m`. | Catch invalid dates before search and let Q2 apply the time zone. |
| JQL empty values | `NULL` means `EMPTY`. Fields that support both equality and empty checks also accept `= EMPTY` and `!= EMPTY`. Lists require concrete values. | Keep missing values distinct from quoted text. |
| JQL sorting | Sort by any listed field except `text`. An omitted direction means ascending. | `text` searches two fields and has no single sort value. |
| JQL printing | Use canonical field names, word operators for logic, explicit directions and double quotes for strings and calendar dates. | Give equivalent spellings one form. The printed query can be longer than the input. |
| Search and count | Empty JQL matches all visible issues. Count is exact. | One organization per server and one database for reads and writes. |
| Search fields | Without fields, return only issue IDs. Requested fields and expansions follow `getIssue`. Ignore reconciliation, archive and fail-fast options. | Reads see committed writes. There are no archived projects or optional field loaders. |
| Search pages | Default 50, minimum 1, maximum 200. A token works for the same viewer and exact JQL until restart. Editing the last issue can move the page boundary. If it was deleted, the answer is 400. | Sign the last visible ID and query time with a key held in memory. |
| Search order | Newest first by default. Empty values last either way. Break ties by descending issue ID. Key ranges and sorting use issue ID. | IDs are unique across projects and survive key changes. |
| JQL field order | Higher priorities compare greater. Sort other choices, projects and people by stored ID, categories from To Do to Done, labels in stored array order and descriptions by plain text. | Stable across interface languages. |
| JQL projects | Match visible ID, then current or former key, then name ignoring case. The lowest visible ID breaks a name tie. | Names can repeat. Hidden and missing references give the same error. |
| JQL people | Match a visible account ID, then a name ignoring case, or use `currentUser()`. Your own email address works too, and for administrators everyone's. You can name the people you can see and those on visible issues. The lowest account ID breaks a name tie. | Names can repeat. Hidden and missing people give the same error. |
| JQL text | Match all whole words in any order, ignoring case. Words can span the summary and description. Percent, underscore and backslash are literal. Labels match exactly. | Avoid language-specific stemming and wildcard syntax. |
| JQL missing values | Empty label lists and descriptions without text count as missing. Negative comparisons skip missing values. | Keep empty checks explicit. |
| JQL dates | Use UTC, midnight for dates alone, and discard time for due dates. Relative dates use the first page's clock and must fit a Go duration. | Keep page boundaries consistent until user time zones exist. |
| JQL parse | Parse 1 to 100 queries. Syntax errors return 400 with a position. Check values by default, give warnings for `warn` and skip lookups for `none`. Report `!~` as `~=` in the tree. | Bound batch work and use the contract's operator spelling. |
| Search limits | A statement taking over five seconds returns 503. | Keep hard searches from holding the database. |
| Filters | Only the owner can read or change a filter, even for administrators and with overrides. Others get 404. Reject share and edit permissions, shared users and subscriptions. | Sharing is out of scope. |
| Creating filters | Trim names, unique per owner ignoring case, 1 to 255 characters. Limit each owner to 500 filters. Accept a favourite flag. | Keep personal lists small enough to read in one request. |
| Saving filters | Require a name. Missing JQL and description start empty. Keep omitted values on update. Check syntax only. | A missing value must not prevent renaming a saved search. |
| Listing filters | Always include JQL and owner. Ignore expansions and includeFavourites. Sort by name then ID. | Every favourite belongs to the viewer. |
| Filter search | Match names and owner display names ignoring case, names exactly unless substring matching is requested. Shared group and project searches return nothing. Default 50, maximum 100 per page. | Private filters have no shares. |
| `createIssue` | New issues get the first status in the To Do category, by position. Without one, answer 409. | Workflows will choose it later. |
| `createIssue` | Existing and new issues start on the board. | The contract specifies no Kanban default. Keep the current workflow. |
| `getIssue` | Include the read-only boolean `properties.inBacklog`. | Show the location without scanning the backlog or adding a form field. |
| Board and backlog reads | Split the project order by location. Both use B2 tokens, limits, fields and query restrictions. | Each issue appears in one list. |
| Board and backlog moves | Members and Administrators may move issues. Only issues with a status in the To Do category may enter the backlog. Refuse the whole batch with 400 for others. | Keep active and finished work visible. |
| Board and backlog moves | Keep rank unless given a B2 anchor in the same project. Apply B2 validation and mixed 207 results. Hidden and missing boards or issues give 404 even for the board move. | One project order and one privacy rule. |
| Moves and transitions | A status change puts the issue on the board. A real location change updates the issue and records `location` (Board or Backlog) alongside any status change. | Preserve status on moves and keep one history entry per save. |
| Version 2 | Only the operations that jira-cli needs work under `/rest/api/2/`: `serverInfo`, `myself`, `field`, `project`, `issue/createmeta`, and creating, editing, moving, commenting on and deleting an issue. They aren't in the contract. | [jira-cli](clients.md) can't start without them. New clients should use version 3. |
| Version 2 rich text | A string becomes paragraphs and line breaks. Wiki markup stays as it was typed. Answers are in the version 3 format. | Nothing is lost, and no second text format has to be kept up. |
| Version 2 edits and comments | An empty `parent` and the mark of a public comment (`sd.public.comment` with `internal` false) are ignored. An internal comment is refused. | jira-cli always sends them. An internal comment would be shown to too many people. |
| Version 2 `issue/createmeta` | Only `projectKeys` and `expand` have an effect. | Every project has the same types. |
| JQL fields | `createdDate` and `updatedDate` mean `created` and `updated`. | Documented names, and jira-cli uses them. |
| Custom fields | Server administrators manage definitions, contexts and choices. Everyone signed in can read active field details and individual choices. One global context per field uses the numeric part of its ID. | All issue types in all projects use the same fields. |
| Field definitions | Trim names to 1–255 characters. Names can repeat. The type is permanent. Count trash towards the 200 field limit. Ignore searcherKey. | IDs distinguish fields. Restoring always fits. JQL comes later. |
| Field search | Include active system and custom fields by default. Filter by ID, type and case-insensitive name substring. Order only by name, ascending by default. Ignore expand and projectIds. | Fields have no project scope, screens or usage counts. |
| Field, context and option pages | Default 50, maximum 100. Match option text by substring ignoring case. Ignore onlyOptions and refuse child options. | Lists stay small and choices are flat. |
| Choices | Trim to 1–255 characters. Require distinct text ignoring case. Count disabled choices towards 1,000. Move choices in request order. Refuse deletion while used. | Old selections must stay readable. |
| Field trash | Hide values, choices and history items until restored. Permanent deletion requires trash and cascades to values and choices. Old history items remain in the audit data and are never served again. | Keep mixed entries intact and avoid rewriting private issue histories. |
| Field deletion | Return 303 with a completed task, the field URL as self and submittedBy zero. Trash and restore return empty objects. | Synchronous deletion, no task service or numeric account IDs. |
| Custom issue fields | All are optional and navigable. Unset values are null. Set by ID through fields or one update.set. Null and empty lists clear any type, and so does an empty short text. Preserve list order and refuse duplicates. | A single replacement is unambiguous and avoids losing unrelated edits. |
| Custom text and dates | Short text keeps whitespace and accepts up to 255 Unicode characters. Long text uses description documents. Dates use YYYY-MM-DD in years 0001–9999. | Reuse the issue formats and avoid an ambiguous year zero. |
| Custom numbers | JSON numbers with up to 15 significant decimal digits, ignoring leading and trailing zeros. Accept exponents within finite binary64 range and reject nonzero values that underflow to zero. Store exact decimals. | Keep ordinary clients interoperable without rounding in storage. |
| Custom selections | Choice ID wins over value. Match value ignoring case. Offer enabled choices only. People use accountId or id and the same eligibility as assignees. Existing selections can stay after disabling or loss of eligibility. | Preserve what was chosen without allowing new invalid selections. |
| Custom history | Use fieldtype custom, the stable fieldId and the name at edit time as field. Store choice and person IDs and display text in list order, separated by comma and space. Omit document contents as for descriptions. | Renames leave history readable without copying long documents. |
| Named permissions | The [P3 table](../designs/p3-named-permissions.md) lists the grants. SCHEDULE_ISSUES covers order and backlog. Due dates use EDIT_ISSUES. | Preserve the existing roles and workflow. |
| Comments | Omit EDIT_ALL_COMMENTS. Own-comment grants require both authorship and a current grant. | Nobody can edit someone else's words, even a server administrator. |
| Assignment | ASSIGNABLE_USER requires active membership as Member or Administrator, including for server administrators. | Match the assignment list even when a person can work without joining. |
| Reporter | MODIFY_REPORTER belongs only to server administrators. Changing the reporter without it still gives a reporter field error for an editor. | Keep mixed edits atomic and existing client errors intact. |
| Global permissions | ADMINISTER and CREATE_PROJECT belong to server administrators. USER_PICKER lets every signed-in person search visible people. | Directory privacy still applies. |
| `getAllPermissions` | Return the key, English name and scope of each supported permission to anyone signed in. | Keys identify permissions. There are no separate numeric IDs. |
| `getMyPermissions` | Accept one project or issue by ID or key. Without context a project grant means at least one visible project grants it. Hidden contexts give 404. | Issues inherit project permissions. |
| `getMyPermissions` | Omit permissions for all keys or send comma-separated or repeated lists. Reject empty or unknown keys, multiple contexts, UUIDs and comment contexts with 400. | Avoid guessing what a client meant. |
| `getBulkPermissions` | Check the caller, or another active account for server administrators only. Omit hidden, missing and denied IDs. Merge grants in request order without duplicates. | Never disclose private projects or other people's access to ordinary users. |
| `getBulkPermissions` | Require 1 to 10,000 checks, counting each global key and each project key paired with a positive project or issue ID. Reject unknown or misplaced keys and groups without IDs. | Bound the work and avoid accidental checks across every project. |
| Watching issues | Everyone who can see the issue can list watchers and change their own watch, including Viewers. Project and server administrators can change another person's watch. | A watch changes neither issue history nor the updated time. |
| Watcher visibility | Count and list only active accounts with access, ordered by display name then account ID. Keep choices when access is lost. | Restoring access restores the watch without exposing former members. |
| Adding and removing watchers | Send the account ID as a JSON string to add or as a single `accountId` parameter to remove. No username or implied account. Repeats succeed. Unknown, inactive and inaccessible targets give 400. | Require an explicit choice and avoid disclosing account details. |
| Automatic watching | Start when someone becomes reporter or assignee or posts a comment. An explicit removal prevents automatic restarts until an explicit add. Seed existing reporters and assignees with access on upgrade. | Respect a stop even when someone else reassigns the issue. Old comments alone do not imply continuing interest. |
| Account preference | GET and PUT `/rest/gidora/1/auto-watch` read and write a JSON boolean for the caller. The default is true. Changes affect future events only. | Keep existing choices and use one setting across devices. |
| Issue reads | `watches` includes the link, count and caller's watch flag. Only the watchers operation includes names. | Keep lists of issues small. |
| JQL watcher | `watcher` accepts the same people and `currentUser()` as assignee. Equality and IN match any visible watcher. Negatives require a nonempty list with no match. IS EMPTY means no visible watchers. Sort by the ordered account IDs. | Follow label comparisons and keep paging stable. |
| OpenID Connect settings | One provider per server. Require a fixed public origin. Expose only enabled and, when enabled, name (default “single sign-on”) without signing in. | The sign-in page needs a label. The request host must never choose the callback. |
| OpenID Connect discovery | Cache success until restart and retry failures on demand. Allow ten seconds per provider request. Require HTTPS except on loopback and refuse HTTP redirects on server requests. | Keep passwords working during outages and avoid forwarding credentials. |
| OpenID Connect start | Use a ten-minute callback cookie and consume its hash on every callback. Allow a local return path of up to 2,500 bytes, defaulting to `/`. | Prevent replay across servers and keep the encoded cookie under 4 KiB. |
| OpenID Connect callback | Accept asymmetric signatures only. Check azp when supplied and require it with multiple audiences. Redirect failures with [fixed codes](../designs/l1-openid-sign-in.md). | Bind the token to this client and keep provider text private. |
| OpenID Connect links | Match a verified address once, ignoring case. Keep one issuer and subject per account, even after deactivation. A conflicting first link fails. | A change of address must never transfer access. |
| OpenID Connect sessions | Require an active account and use the password session lifetime and cookie. Sign out locally. | Keep roles and access checks the same and leave other applications signed in. |
