// Package metadata lists the issue types, statuses, priorities and resolutions.
// They are the same in every project for now. Only statuses are in the database.
package metadata

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/api"
)

// Entry is one choice. Its ID is stored with each issue, so never reuse one.
type Entry struct {
	ID                int
	Name, Description string
}

// PriorityMedium is what new issues get.
const PriorityMedium = 3

// The choices, in the order people see them.
var (
	Types = []Entry{
		{1, "Task", "A piece of work."},
		{2, "Bug", "Something that is broken."},
		{3, "Story", "Something a user wants to do."},
	}
	Priorities  = []Entry{{1, "Highest", ""}, {2, "High", ""}, {PriorityMedium, "Medium", ""}, {4, "Low", ""}, {5, "Lowest", ""}}
	Resolutions = []Entry{{1, "Done", "The work is finished."}}
)

var priorityColors = map[int]string{1: "#b42318", 2: "#c4320a", PriorityMedium: "#b54708", 4: "#175cd3", 5: "#475467"}

// Find returns the entry with this ID, or if id is empty, with this name.
func Find(list []Entry, id, name string) (Entry, bool) {
	for _, e := range list {
		if id != "" && strconv.Itoa(e.ID) == id || id == "" && strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return Entry{}, false
}

// ByID returns the entry with this ID, which must exist.
func ByID(list []Entry, id int) Entry {
	e, ok := Find(list, strconv.Itoa(id), "")
	if !ok {
		panic(fmt.Sprintf("no entry with ID %d", id))
	}
	return e
}

func ptr[T any](v T) *T { return &v }

// TypeAPI returns an issue type in the API's format.
func TypeAPI(e Entry, origin string) api.IssueTypeDetails {
	return api.IssueTypeDetails{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/issuetype/%d", origin, e.ID)), Id: ptr(strconv.Itoa(e.ID)),
		Name: &e.Name, Description: &e.Description, Subtask: ptr(false), HierarchyLevel: ptr(int32(0)),
	}
}

// TypesAPI returns every issue type in the API's format.
func TypesAPI(origin string) []api.IssueTypeDetails {
	out := make([]api.IssueTypeDetails, len(Types))
	for i, e := range Types {
		out[i] = TypeAPI(e, origin)
	}
	return out
}

// PriorityAPI returns a priority in the API's format.
func PriorityAPI(e Entry, origin string) api.Priority {
	return api.Priority{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/priority/%d", origin, e.ID)), Id: ptr(strconv.Itoa(e.ID)),
		Name: &e.Name, Description: &e.Description, StatusColor: ptr(priorityColors[e.ID]), IsDefault: ptr(e.ID == PriorityMedium),
	}
}

func resolutionLink(origin string, e Entry) string {
	return fmt.Sprintf("%s/rest/api/3/resolution/%d", origin, e.ID)
}
