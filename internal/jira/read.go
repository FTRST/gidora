package jira

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"

	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

type Person struct {
	AccountID, DisplayName, EmailAddress, AccountType string
	Active                                            *bool
}

type Project struct {
	ID, Key, Name, Description string
	Lead                       Person
}

type Status struct {
	ID, Name       string
	StatusCategory struct{ Key metadata.Category }
}

type Issue struct {
	ID, Key string
	Raw     json.RawMessage `json:"-"`
	custom  map[string][]string
	Fields  struct {
		Parent                             *struct{}
		Summary, Created, Updated, DueDate string
		Labels                             []string
		Creator, Reporter, Assignee        Person
		Description                        json.RawMessage
		IssueType                          struct {
			Name    string
			Subtask bool
		}
		Priority, Resolution  struct{ Name string }
		Status                Status
		Security              *struct{}
		Comment               *commentPage
		Attachment            []attachment
		IssueLinks            []json.RawMessage
		Versions, FixVersions []issueVersion
		Components            []struct{ Name, Description string }
		Worklog               struct {
			Total    int
			Worklogs []struct {
				Author, UpdateAuthor Person
				Visibility           *struct{}
			}
		}
		Votes   struct{ Votes int }
		Watches struct{ WatchCount int }
	}
}

type issueVersion struct {
	Name, Description, ReleaseDate string
	Released, Archived             bool
}

type commentPage struct {
	StartAt  int
	Total    *int
	Comments []Comment
}

type Comment struct {
	ID, Created, Updated string
	Author, UpdateAuthor Person
	Body                 json.RawMessage
	Visibility           *struct{ Type, Value string }
	JsdPublic            *bool
}

type History struct {
	ID string
	// The bulk example uses milliseconds, the Changelog schema a date string.
	Created json.RawMessage
	Author  Person
	Items   []historyItem
}

type historyItem struct {
	Field, FieldID, From, FromString, To, ToString string
	custom                                         *issues.Change
}

func (item historyItem) key() string {
	if item.FieldID != "" {
		return item.FieldID
	}
	return item.Field
}

var projectKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// values reads offset pages. Jira can return fewer rows than requested.
func values[T any](ctx context.Context, c *Client, path string, q url.Values, visit func(T) error) error {
	for start := 0; ; {
		q.Set("startAt", strconv.Itoa(start))
		q.Set("maxResults", "50")
		var page struct {
			StartAt int
			Total   *int
			IsLast  *bool
			Values  []T
		}
		if err := c.read(ctx, path, q, nil, &page); err != nil {
			return err
		}
		if page.StartAt != start || page.Values == nil {
			return invalid
		}
		for _, v := range page.Values {
			if err := visit(v); err != nil {
				return err
			}
		}
		start += len(page.Values)
		if page.IsLast != nil && *page.IsLast || page.Total != nil && start >= *page.Total {
			return nil
		}
		if len(page.Values) == 0 || page.IsLast == nil && page.Total == nil {
			return invalid
		}
	}
}

// Issues keeps the original JSON only for the page being visited.
func (c *Client) Issues(ctx context.Context, key string, visit func([]Issue) error) error {
	if !projectKey.MatchString(key) {
		return invalid
	}
	q := url.Values{"jql": {`project = "` + key + `" ORDER BY key ASC`}, "fields": {"*all"}, "maxResults": {"50"}}
	for {
		var page struct {
			Issues        []json.RawMessage
			NextPageToken string
			IsLast        *bool
			Warnings      []json.RawMessage
		}
		if err := c.read(ctx, platform+"search/jql", q, nil, &page); err != nil {
			return err
		}
		if page.Issues == nil || len(page.Warnings) > 0 {
			return invalid
		}
		batch := make([]Issue, len(page.Issues))
		for i, raw := range page.Issues {
			issue := &batch[i]
			if json.Unmarshal(raw, issue) != nil || issue.ID == "" || issue.Fields.IssueType.Name == "" || issue.Fields.Status.Name == "" {
				return invalid
			}
			issue.Raw = raw
		}
		if len(batch) > 0 {
			if err := visit(batch); err != nil {
				return err
			}
		}
		if page.NextPageToken == "" {
			if page.IsLast != nil && !*page.IsLast {
				return invalid
			}
			return nil
		}
		if page.NextPageToken == q.Get("nextPageToken") {
			return invalid
		}
		q.Set("nextPageToken", page.NextPageToken)
	}
}

func (c *Client) Comments(ctx context.Context, i Issue, visit func(Comment)) error {
	p := i.Fields.Comment
	if p == nil {
		return nil
	}
	if p.Total != nil && p.StartAt == 0 && *p.Total == len(p.Comments) {
		for _, comment := range p.Comments {
			visit(comment)
		}
		return nil
	}
	for start := 0; ; {
		var page commentPage
		q := url.Values{"startAt": {strconv.Itoa(start)}, "maxResults": {"50"}}
		if err := c.read(ctx, platform+"issue/"+i.Key+"/comment", q, nil, &page); err != nil {
			return err
		}
		if page.Total == nil || page.StartAt != start || page.Comments == nil {
			return invalid
		}
		for _, comment := range page.Comments {
			visit(comment)
		}
		start += len(page.Comments)
		if start >= *page.Total {
			return nil
		}
		if len(page.Comments) == 0 {
			return invalid
		}
	}
}

func (c *Client) Histories(ctx context.Context, batch []Issue, visit func(key string, h History)) error {
	ids := make([]string, len(batch))
	keys := map[string]string{}
	for j, i := range batch {
		ids[j] = i.ID
		keys[i.ID] = i.Key
	}
	body := map[string]any{"issueIdsOrKeys": ids, "maxResults": 100}
	for {
		var page struct {
			IssueChangeLogs []struct {
				IssueID         string
				ChangeHistories []History
			}
			NextPageToken string
		}
		if err := c.read(ctx, platform+"changelog/bulkfetch", nil, body, &page); err != nil {
			return err
		}
		if page.IssueChangeLogs == nil {
			return invalid
		}
		for _, log := range page.IssueChangeLogs {
			key := keys[log.IssueID]
			if key == "" {
				return invalid
			}
			for _, h := range log.ChangeHistories {
				visit(key, h)
			}
		}
		if page.NextPageToken == "" {
			return nil
		}
		if body["nextPageToken"] == page.NextPageToken {
			return invalid
		}
		body["nextPageToken"] = page.NextPageToken
	}
}
