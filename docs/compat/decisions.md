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
| `createIssue` | `transition`, `properties` and `historyMetadata` are ignored. | They don't exist yet. B2 adds transitions. |
| `createIssue`, `editIssue`, `assignIssue` | Assigning to `-1`, the default assignee, leaves the issue unassigned. | Projects have no default assignee. |
| `createIssue`, `editIssue` | Only administrators can choose the `reporter`. | It is for imports. Everyone else reports as themselves. |
| `deleteIssue` | Administrators and the project lead can delete. Others who can see the issue get 403. | Deleting can't be undone. P2 adds roles. |
| `getIssue` | `expand` and `properties` are ignored. | They need features that don't exist yet. |
| Rich text | Any kind of content is accepted and returned unchanged. The web app will show a placeholder for kinds it doesn't know. | Nothing is lost for other clients. |
| Rich text | Links may use `http`, `https`, `mailto` or `tel`, or point within the site. | Others could run a script when clicked. |
| `updateProject` | A former key of a project keeps working for the project and its issues, and no other project can take it. Answers contain the new key. Moving the project to the trash frees its former keys. | As documented for Jira. Old links must not break. |
| `getFields` | Lists exactly the fields that issues have, also `reporter`, which only administrators can set. `clauseNames`, `orderable` and `searchable` are left out. | They describe searching and sorting, which don't exist yet. |
| Issue types, statuses, priorities, resolutions | Icons, avatars, `scope`, `entityId` and `schemes` are left out. | They don't exist in Gidora. |
| `searchPriorities` | `priorityName` finds text anywhere in the name, in any case. `projectId` and `expand` are ignored. | Every project has the same priorities, and there are no priority schemes. |
| `searchResolutions` | The only resolution, Done, is the default. | Every finished issue gets it. |
| `getStatusCategories` | Lists only the categories that statuses use. | One without a status has no use yet. |
| `getAllLabels` | Lists only labels of issues you can see, in alphabetical order. `query` finds text anywhere in a label, in any case. `scope` is ignored. | A label can reveal a private project. The meaning of `scope` isn't documented. |
| `getUser`, `findUsers`, `getAllUsers` | Administrators see everyone. Others see themselves and the people they share a project with as members. Anyone else is not found. | Private by default. |
| `getUser` | Without `accountId` the answer is 400. `username` and `key` don't work. `expand=groups` works for yourself and for administrators; other values are ignored. | Gidora has only account IDs. Who is an administrator is not for everyone. |
| User details | Avatars, locale, `applicationRoles` and the older `name` and `key` are left out. `timeZone` is always UTC. | They don't exist in Gidora. |
| `findUsers`, `findAssignableUsers` | `query` finds text anywhere in the name. It finds email addresses only for administrators. Only active people are found, by name. | Otherwise anyone could test which addresses exist. |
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
| Issue writes | Members and Administrators can create, edit, assign and delete issues. Viewers can only read. Choosing another reporter still requires server administration. | The same rule covers all ordinary issue changes. |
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
