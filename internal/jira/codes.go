package jira

import (
	"fmt"
	"maps"
	"slices"

	"github.com/occupysaas/gidora/internal/api"
)

type note struct {
	Code string
	Args []string
}

var skipCode = map[string]string{"too large": "large", full: "full", "wrong size": "size", "HTTP 403": "forbidden", "HTTP 404": "gone"}

func english(value any) string {
	n, ok := value.(note)
	if !ok {
		return value.(string)
	}
	a := n.Args
	switch n.Code {
	case "category":
		return "Gidora status with a different category: " + a[0]
	case "existing":
		return "Gidora existing account: " + a[0]
	case "renamed":
		return fmt.Sprintf("Imported status %s as %s.", a[0], a[1])
	case "summary":
		return fmt.Sprintf("Issues imported %s. Members %s. Accounts created %s. Activate new accounts in People.", a[0], a[1], a[2])
	}
	for reason, code := range skipCode {
		if n.Code == code {
			return fmt.Sprintf("%s: skipped %s (%s).", a[0], a[1], reason)
		}
	}
	return ""
}

func (r *report) results() []api.JiraFinding {
	out := []api.JiraFinding{}
	for _, v := range r.notes {
		n, ok := v.(note)
		if !ok {
			n = note{codes[v.(string)], []string{}}
		}
		out = append(out, api.JiraFinding{Group: "notes", Code: n.Code, Args: n.Args})
	}
	groups := map[string]string{comes: "comes", changes: "changes", behind: "behind"}
	for _, label := range slices.Sorted(maps.Keys(r.findings)) {
		f := r.findings[label]
		out = append(out, api.JiraFinding{Group: groups[f.section], Code: codes[label], Count: f.count, Args: append([]string{}, f.keys...)})
	}
	return out
}

var codes = map[string]string{
	"Jira did not show all project roles. Membership is incomplete.":     "roles",
	"Jira did not show all boards or sprints. Counts may be incomplete.": "boardsHidden",
	"No active Gidora administrator. Key availability is unknown.":       "unknown",
	"Gidora project key is taken. Import would stop.":                    "taken",
	"Gidora project key is free.":                                        "free",
	"Project name shortened or trimmed.":                                 "shortName",
	"The importing administrator leads this project.":                    "lead",
	"No issues visible to this account.":                                 "noIssues",
	"Missing issue numbers left unused":                                  "gaps",
	"Apps with a role in the project":                                    "apps",
	"Group memberships not expanded":                                     "groups",
	"Direct role members subject to account matching":                    "members",
	"Sprints on Scrum boards":                                            "sprints",
	"Unsafe links removed":                                               "links",
	"Pictures in texts shown by description only":                        "pictures",
	"Documents needing repair":                                           "repair",
	"Documents converted to plain text":                                  "plain",
	"Issues keeping their original keys":                                 "keys",
	"Restricted work logs":                                               "restrictedLogs",
	"Work logs for a role or group with the same name":                   "limitedLogs",
	"Work logs that Jira did not show":                                   "hiddenLogs",
	"Time estimates":                                                     "estimates",
	"Web links are only read during the import.":                         "webLinksLater",
	"Web links":             "webLinks",
	"Web links adjusted":    "webLinksChanged",
	"Unsupported web links": "webLinksRefused",
	"Issues whose web links Jira did not show":                 "webLinksHidden",
	"Parents in other projects or at another level":            "otherParents",
	"Sub-tasks without a parent changed to another type":       "orphans",
	"Links to other projects, added once both are imported":    "otherLinks",
	"Links to issues that are not here yet":                    "missingLinks",
	"Link types added":                                         "linkKinds",
	"Importing administrator used for missing work log author": "logAuthor",
	"Issues changed to Task with a type label":                 "task",
	"Issues changed to another type with a type label":         "otherType",
	"Issues keeping their type":                                "types",
	"Issues with priority changed to Medium":                   "medium",
	"Issues with priority changed to another priority":         "otherPriority",
	"Issues keeping their priority":                            "priorities",
	"Resolutions changed to follow status":                     "resolution",
	"Secured issues limited to project administrators":         "secured",
	"Links to parent issues":                                   "subtasks",
	"Descriptions":                                             "descriptions",
	"Issues without comment information":                       "missingComments",
	"Files too large":                                          "oversize",
	"Files (contents unchecked)":                               "files",
	"Watches (identities unchecked)":                           "watches",
	"Links between issues":                                     "related",
	"Component references":                                     "components",
	"Version references":                                       "versions",
	"Work logs":                                                "logs",
	"Votes (identities unchecked)":                             "votes",
	"Votes saved":                                              "voters",
	"Votes without an identity":                                "anonymousVotes",
	"Jira denied access to voters on these issues":             "deniedVotes",
	"Voter lists no longer available":                          "missingVotes",
	"Custom field values":                                      "custom",
	"Unsupported custom field values":                          "unsupported",
	"Restricted comments":                                      "restricted",
	"Comments":                                                 "comments",
	"Comments for a role or group with the same name":          "limitedComments",
	"Unsupported history items":                                "unsupportedHistory",
	"History items with author and date":                       "history",
	"Statuses by name and category":                            "statuses",
	"People found":                                             "found",
	"Workflows allowing every move":                            "workflow",
	"Inactive people in Jira":                                  "inactive",
	"People without an email address":                          "hidden",
	"History entries without supported fields":                 "emptyHistory",
	"Files skipped":                                            "skipped",
	"Files imported":                                           "saved",
	"Issues no longer available":                               "unavailable",
	"Importing administrator used for missing reporter":        "reporter",
	"Importing administrator used for missing comment author":  "commentAuthor",
	"Importing administrator used for missing history author":  "historyAuthor",
	"Importing administrator used for missing file author":     "fileAuthor",
	"Summaries adjusted":                                       "summaries",
	"Component names adjusted":                                 "componentNames",
	"Version names adjusted":                                   "versionNames",
	"Labels adjusted or omitted":                               "labels",
	"Watches without an identity":                              "anonymous",
	"Watches saved subject to issue access":                    "watchers",
	"Jira denied access to watchers on these issues":           "deniedWatches",
	"Watcher lists no longer available":                        "missingWatches",
	"Custom field names adjusted":                              "fieldNames",
	"Custom fields above the server limit":                     "fieldLimit",
	"Duplicate custom field values removed":                    "duplicateValues",
	"Extra open sprint memberships omitted":                    "extraSprints",
	"Invalid custom field values":                              "invalidValues",
	"Invalid sprint dates omitted":                             "sprintDates",
	"Invalid sprint lists":                                     "sprintLists",
	"List changes kept as text":                                "listChanges",
	"Option labels adjusted":                                   "optionLabels",
	"Options above the server limit":                           "optionLimit",
	"Other active sprints moved to future":                     "activeSprints",
	"Short text values shortened":                              "shortTexts",
	"Sprint end used for completion":                           "sprintEnds",
	"Sprint memberships without a known Scrum sprint":          "unknownSprints",
	"Sprint names or goals adjusted":                           "sprintNames",
	"Values mapped to the same custom field":                   "sameField",
}
