// Package metadata lists the issue types, statuses, priorities and resolutions.
// Each project's workflow selects from the shared statuses.
package metadata

import (
	"fmt"
	"strconv"
	"strings"
)

// Entry is one choice. Its ID is stored with each issue, so never reuse one.
type Entry struct {
	ID                int
	Name, Description string
}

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
