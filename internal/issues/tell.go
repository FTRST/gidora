package issues

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
)

const (
	mostToTell     = 100  // people for one message
	longestMessage = 1000 // characters, like the messages of rules
	// What one person can send in an hour.
	hourlyMessages = 30
	hourlyTold     = 1000
)

// tell sends people a message about the issue. The answer doesn't say who got
// it: who can't see the issue, or doesn't want messages, gets nothing.
func (s *Service) tell(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.Notification](w, r)
	if err != nil {
		return err
	}
	message := strings.TrimSpace(deref(in.TextBody))
	wrong := map[string]string{}
	if message == "" {
		wrong["textBody"] = "Enter a message as plain text."
	}
	subject := strings.TrimSpace(deref(in.Subject))
	if strings.ContainsAny(subject, "\r\n") {
		wrong["subject"] = "Enter a subject of one line."
	}
	if subject != "" {
		message = subject + "\n" + message
	}
	if utf8.RuneCountInString(message) > longestMessage {
		wrong["textBody"] = "Enter up to 1,000 characters, with the subject."
	}
	if in.To == nil {
		wrong["to"] = "Choose who to tell."
	}
	if limit := in.Restrict; limit != nil && (limit.GroupIds != nil && len(*limit.GroupIds) > 0 || limit.Groups != nil && len(*limit.Groups) > 0 || limit.Permissions != nil && len(*limit.Permissions) > 0) {
		wrong["restrict"] = "Recipients can't be limited further. Only people who can see the issue get the message."
	}
	if len(wrong) > 0 {
		return httpapi.Invalid(wrong)
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		i, _, err := writable(r, tx, u, access.AddComments)
		if err != nil {
			return err
		}
		targets, err := i.targets(ctx, tx, u, *in.To)
		if err != nil {
			return err
		}
		// The last lock, for one message of this person at a time.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(712410, hashtext($1))", u.AccountID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM message_usage WHERE sender = $1 AND used_at <= statement_timestamp() - interval '1 hour'", u.AccountID); err != nil {
			return err
		}
		done, err := tx.Exec(ctx, `INSERT INTO message_usage (sender, targets) SELECT $1, $2::integer
			FROM message_usage WHERE sender = $1 HAVING count(*) < $3 AND coalesce(sum(targets), 0) + $2::integer <= $4`, u.AccountID, len(targets), hourlyMessages, hourlyTold)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return httpapi.Fail(http.StatusTooManyRequests, "You sent many messages in the last hour. Try again later.")
		}
		return notifications.Message(ctx, tx, u.AccountID, i.id, targets, message)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// targets returns the accounts that a message names, without its sender. Errors
// say only what the sender can find out anyway.
func (i issue) targets(ctx context.Context, tx pgx.Tx, u auth.User, to api.NotificationRecipients) ([]string, error) {
	refuse := func(message string) ([]string, error) {
		return nil, httpapi.Invalid(map[string]string{"to": message})
	}
	yes := func(flag *bool) bool { return flag != nil && *flag }
	var people []string
	if yes(to.Assignee) && i.assignee != nil {
		people = append(people, *i.assignee)
	}
	if yes(to.Reporter) {
		people = append(people, i.reporter)
	}
	if yes(to.Watchers) {
		people = append(people, i.watchers...)
	}
	if yes(to.Voters) {
		people = append(people, i.voters...)
	}
	if to.Users != nil {
		var named []string
		for _, person := range *to.Users {
			named = append(named, deref(person.AccountId))
		}
		slices.Sort(named)
		named = slices.Compact(named)
		if len(named) > mostToTell {
			return refuse("Choose up to 100 people.")
		}
		var known int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM users WHERE account_id = ANY($1) AND account_id IN (SELECT visible_users($2))", named, u.AccountID).Scan(&known); err != nil {
			return nil, err
		}
		if known != len(named) {
			return refuse("Choose people who have an account.")
		}
		people = append(people, named...)
	}
	groups := map[string]bool{}
	if to.GroupIds != nil {
		for _, id := range *to.GroupIds {
			groups[id] = true
		}
	}
	names := map[string]bool{}
	if to.Groups != nil {
		for _, g := range *to.Groups {
			if id := deref(g.GroupId); id != "" {
				groups[id] = true
			} else {
				names[strings.ToLower(deref(g.Name))] = true
			}
		}
	}
	for id := range groups {
		members, err := i.members(ctx, tx, u, "g.id::text", id)
		if err != nil {
			return nil, err
		}
		people = append(people, members...)
	}
	for name := range names {
		members, err := i.members(ctx, tx, u, "lower(g.name)", name)
		if err != nil {
			return nil, err
		}
		people = append(people, members...)
	}
	slices.Sort(people)
	people = slices.DeleteFunc(slices.Compact(people), func(id string) bool { return id == u.AccountID })
	if len(people) == 0 && len(groups)+len(names) == 0 {
		return refuse("Choose someone other than yourself. The issue may have no assignee, watchers or voters.")
	}
	if len(people) > mostToTell {
		return refuse("These are more than 100 people. Choose fewer.")
	}
	return people, nil
}

// members returns who is in a group and can see the issue. The group must be one
// that a text in the project can mention. column is SQL.
func (i issue) members(ctx context.Context, tx pgx.Tx, u auth.User, column, value string) ([]string, error) {
	var members []string
	var found bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+notifications.Mentionable+` WHERE pg.project_id = i.project_id AND `+column+` = $3),
			ARRAY(SELECT m.account_id FROM `+notifications.Mentionable+` JOIN group_people m ON m.group_id = g.id
				WHERE pg.project_id = i.project_id AND `+column+` = $3 AND `+access.VisibleIssue("i", "m.account_id")+` LIMIT 102)
		FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2"), i.id, u.AccountID, value).Scan(&found, &members)
	if err == nil && !found {
		err = httpapi.Invalid(map[string]string{"to": "Choose groups that have a role in the project."})
	}
	return members, err
}
