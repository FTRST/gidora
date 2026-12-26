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
| `addComment`, `updateComment` | Anything but `body` is refused with a message for that field, above all `visibility`. | Dropping `visibility` silently would show a comment to too many people. |
| `addComment`, `updateComment` | A comment with only blank paragraphs is refused. | It says nothing. |
| `updateComment` | Only its author can edit a comment. Others who can see the issue get 403. `notifyUsers` and `overrideEditableFlag` are ignored. | Nobody should change what someone else said. Gidora sends no notifications. |
| `deleteComment` | The author, the project lead and administrators can delete. Others who can see the issue get 403. | As for issues. P2 adds roles. |
| `getComments`, `getComment`, `addComment`, `updateComment` | `expand` is ignored, so there is no `renderedBody`. | Clients can show the rich text document. |
| `getComments`, `getChangeLogs` | At most 100 on a page. | The documented default is also 100. |
| Comments | Adding, editing or deleting one updates the issue's `updated` time, but isn't in its history. | The history is for fields. |
| `getChangeLogs` | Oldest first. `field` and `fieldId` are both the field's ID, such as `issuetype`. | One name for each field. |
| `getChangeLogs` | A changed description has no old and new text. | It would store every version of a long text. |
| `getChangeLogs` | Labels in another order aren't a change. Creating an issue isn't an entry. | Their order means nothing. The issue has its own `created` and `reporter`. |
