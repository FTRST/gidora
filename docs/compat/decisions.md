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
| `createIssue` | `transition`, `properties` and `historyMetadata` are ignored. | Status changes use a separate operation. |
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
| `getConfiguration` | Each status has one column in status order, without limits or estimation. There is no custom rank field. | All projects share the same statuses. |
| `getIssuesForBoardJSIS` | Include all project issues in rank order, then ID. New issues go last. The token is the last rank and ID as positive decimal integers separated by a dot. Refuse `startAt`. Pages default to 50 and accept positive sizes up to 100. | Deletions do not shift later pages. Concurrent moves can cross the page boundary. |
| `getIssuesForBoardJSIS` | Refuse `jql` even when empty. Ignore `validateQuery` and `reconcileIssues`. | Search comes in Q2. Reads already use the current database. |
| Board reads | Ignore `expand`. Issue fields follow `getIssue`, including all fields by default. | Share one issue format until expansions are available. |
| `getTransitions`, `doTransition` | Anyone who can edit can move to any other status. The transition ID and name are the target's. The current status is unavailable. Done sets the Done resolution and leaving clears it. There is no resolution date. | One workflow for all projects, with resolution derived from status. |
| `getTransitions` | Filter by exact transition ID. Expanding `transitions.fields` gives empty fields. The three boolean options leave the list in status order. Refuse other options. | No screens, remote conditions or unavailable actions. |
| `doTransition` | Accept only `transition.id`. Refuse extra edits, unknown options and unavailable targets with 400. Either value of `preferFieldAssociatedErrors` gives field errors. | Avoid losing edits. |
| `rankIssues` | Members can place 1–50 distinct issues by ID or key next to one other issue. Refuse custom rank fields, duplicates, self and visible cross-project moves with 400. Ranking leaves the update time alone. | One project order, independent of status and issue history. |
| `rankIssues` | Return 204 on success. Return 404 for a missing or hidden anchor or no visible matches. For a mixed batch, move the matches and return 207 with `entries` in input order, each with the supplied `issue` and numeric `status` (204 or 404). | The contract leaves the body open. Hidden and missing issues must look alike. |
