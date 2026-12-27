package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/rules"
)

const (
	mostActions = 10    // of a rule
	mostText    = 10000 // characters of a parameter
)

// needs is the permission for each kind of action.
var needs = map[string]access.Permission{
	rules.UpdateField:    access.EditIssues,
	rules.ChangeAssignee: access.AssignIssues,
	rules.MoveTo:         access.TransitionIssues,
	rules.Comment:        access.AddComments,
}

// lacks returns a permission that the actions need and grants don't have. Grants
// that depend on the issue don't count.
func (r rule) lacks(grants access.Grants) access.Permission {
	for _, a := range r.actions {
		if need := needs[a.Key]; need != "" && !grants.Can(need) {
			return need
		}
	}
	return ""
}

// checkActions says what is wrong with the actions for u in this project, if
// anything. It runs when a rule is saved and before each run, because fields,
// statuses, choices and people can go away.
func (s *Service) checkActions(ctx context.Context, tx pgx.Tx, u auth.User, project int64, actions []rules.Action) (string, error) {
	keys := []string{}
	for _, a := range actions {
		if a.Key == rules.UpdateField {
			keys = append(keys, a.Parameters["field"])
		}
		for name, text := range a.Parameters {
			if strings.ContainsRune(name, 0) || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > mostText {
				return fmt.Sprintf("Use at most 10,000 characters in %s, and no null characters.", strconv.Quote(name)), nil
			}
		}
	}
	// As when someone saves an issue: the screens first, then the fields.
	if _, err := fields.LockScreens(ctx, tx); err != nil {
		return "", err
	}
	custom, err := fields.List(ctx, tx, keys)
	if err != nil {
		return "", err
	}
	custom, options, err := offered(ctx, tx, u, project, custom)
	if err != nil {
		return "", err
	}
	statuses, err := metadata.ProjectStatuses(ctx, tx, u.AccountID, project)
	if err != nil {
		return "", err
	}
	priorities, err := metadata.ProjectPriorities(ctx, tx, u.AccountID, project)
	if err != nil {
		return "", err
	}
	people := make([][]string, len(actions))
	for n, a := range actions {
		var message string
		switch a.Key {
		case rules.Notify:
			message, err = checkMessage(ctx, tx, u.AccountID, project, a.Parameters)
			if err != nil {
				return "", err
			}
		case rules.Request:
			message = s.Hooks.CheckURL(a.Parameters["url"])
			if n := utf8.RuneCountInString(a.Parameters["secret"]); len(a.Parameters) != 2 || n < 16 || n > 255 {
				message = "Supply an address and a signing secret of 16 to 255 characters."
			}
		default:
			people[n], message = checkAction(a, custom, options, statuses, priorities[project])
		}
		if message != "" {
			return fmt.Sprintf("Action %d: %s", n+1, message), nil
		}
	}
	named := slices.Concat(people...)
	if len(named) == 0 {
		return "", nil
	}
	rows, err := tx.Query(ctx, "SELECT id FROM assignable_users($1, $2) AS a(id) WHERE id = ANY($3)", project, u.AccountID, named)
	if err != nil {
		return "", err
	}
	known, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	for n := range actions {
		for _, person := range people[n] {
			if !slices.Contains(known, person) {
				return fmt.Sprintf("Action %d: Choose an active project member who can be assigned issues.", n+1), nil
			}
		}
	}
	return "", nil
}

// offered keeps the fields that exist in the project for a type, and returns their
// choices by field.
func offered(ctx context.Context, tx pgx.Tx, u auth.User, project int64, custom []fields.Field) ([]fields.Field, map[int64][]fields.Option, error) {
	var ids []int64
	for _, f := range custom {
		ids = append(ids, f.ID)
	}
	uses, err := fields.ReadUses(ctx, tx, u.AccountID, []int64{project}, ids)
	if err != nil {
		return nil, nil, err
	}
	byContext, err := fields.Options(ctx, tx, uses.Contexts())
	if err != nil {
		return nil, nil, err
	}
	options, exists := map[int64][]fields.Option{}, map[int64]bool{}
	for _, use := range uses[project] {
		exists[use.Field] = true
		options[use.Field] = append(options[use.Field], byContext[use.Context]...)
	}
	return slices.DeleteFunc(custom, func(f fields.Field) bool { return !exists[f.ID] }), options, nil
}

// checkAction returns the people that an action names, or what is wrong with it.
func checkAction(a rules.Action, custom []fields.Field, options map[int64][]fields.Option, statuses []metadata.Status, priorities []metadata.Priority) (people []string, message string) {
	only := func(parameter string) string {
		for name := range a.Parameters {
			if name != parameter {
				return fmt.Sprintf("unsupported parameter %q.", name)
			}
		}
		return ""
	}
	switch a.Key {
	case rules.UpdateField:
		if message := a.Check(); message != "" {
			return nil, message
		}
		return issues.CheckAction(a, custom, options, priorities)
	case rules.ChangeAssignee:
		if message := a.Check(); message != "" {
			return nil, message
		}
		switch a.Parameters["type"] {
		case rules.ToPerson:
			return []string{a.Parameters["accountId"]}, ""
		case rules.ToNobody:
			return nil, ""
		}
		return nil, fmt.Sprintf("choose the type %s or %s.", rules.ToPerson, rules.ToNobody)
	case rules.MoveTo:
		if !slices.ContainsFunc(statuses, func(s metadata.Status) bool { return strconv.Itoa(s.ID) == a.Parameters["statusId"] }) {
			return nil, "Choose a status of the project in statusId."
		}
		return nil, only("statusId")
	case rules.Comment:
		if _, wrong := issues.ReadComment(comment(a)); len(wrong) > 0 {
			return nil, wrong["body"]
		}
		return nil, only("text")
	}
	return nil, fmt.Sprintf("the rule %q isn't supported.", a.Key)
}

// comment is what a request to add the comment of an action would contain.
func comment(a rules.Action) map[string]json.RawMessage {
	return map[string]json.RawMessage{"body": issues.PlainDocument(a.Parameters["text"])}
}
