package automation

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/rules"
)

var requestsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can save, enable or try rules that send web requests.")

func (r rule) requests() bool {
	return slices.ContainsFunc(r.actions, func(a rules.Action) bool { return a.Key == rules.Request })
}

func host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Host
}

func (r rule) previewMessages(out *api.AutomationTrial) {
	var hosts []string
	for _, a := range r.actions {
		switch a.Key {
		case rules.Notify:
			out.Notify = new(true)
		case rules.Request:
			hosts = append(hosts, host(a.Parameters["url"]))
		}
	}
	if len(hosts) > 0 {
		out.Hosts = &hosts
	}
}

// Match repeated addresses in order. Never move a secret to a new address.
func (r rule) keepSecrets(before rule) {
	secrets := map[string][]string{}
	for _, a := range before.actions {
		if a.Key == rules.Request {
			address := a.Parameters["url"]
			secrets[address] = append(secrets[address], a.Parameters["secret"])
		}
	}
	for _, a := range r.actions {
		address := a.Parameters["url"]
		old := secrets[address]
		if a.Key != rules.Request || len(old) == 0 {
			continue
		}
		if _, sent := a.Parameters["secret"]; !sent {
			a.Parameters["secret"] = old[0]
		}
		secrets[address] = old[1:]
	}
}

func expand(text, key, summary, status, link string) string {
	return strings.NewReplacer("{issue.key}", key, "{issue.summary}", summary, "{issue.status}", status, "{issue.url}", link).Replace(text)
}

func checkMessage(ctx context.Context, tx pgx.Tx, viewer string, project int64, p map[string]string) (string, error) {
	text := p["text"]
	if len(p) != 2 || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 1000 || strings.ContainsAny(expand(text, "", "", "", ""), "{}") {
		return "Enter up to 1,000 characters. Use only {issue.key}, {issue.summary}, {issue.status} and {issue.url}.", nil
	}
	var named []string
	for target := range strings.SplitSeq(p["recipients"], ",") {
		switch target {
		case "assignee", "reporter", "watchers":
		default:
			named = append(named, target)
		}
	}
	if len(named) == 0 {
		return "", nil
	}
	var valid bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS (
		SELECT unnest($3::text[]) EXCEPT (
			SELECT 'user:' || account_id FROM project_roles WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))
			UNION ALL
			SELECT 'group:' || group_id::text FROM project_groups WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))))`,
		project, viewer, named).Scan(&valid)
	if err != nil {
		return "", err
	}
	if !valid {
		return "Choose the assignee, reporter, watchers, project members or project groups.", nil
	}
	return "", nil
}

func (s *Service) tell(ctx context.Context, tx pgx.Tx, r rule, issue int64, p map[string]string) error {
	var project, key, summary, status string
	var targets []string
	viewer := r.person.AccountID
	err := tx.QueryRow(ctx, `SELECT p.key, p.key || '-' || i.number, i.summary, st.name, ARRAY(
			SELECT DISTINCT account FROM (
				SELECT i.assignee_account_id AS account WHERE 'assignee' = ANY($3::text[])
				UNION ALL SELECT i.reporter_account_id WHERE 'reporter' = ANY($3)
				UNION ALL SELECT w.account_id FROM issue_watchers w WHERE w.issue_id = i.id AND w.watching AND 'watchers' = ANY($3)
				UNION ALL SELECT m.account_id FROM project_roles m WHERE m.project_id = i.project_id
					AND ('user:' || m.account_id = ANY($3) OR 'group:' || m.group_id::text = ANY($3))
			) targets WHERE account IS NOT NULL LIMIT 101)
		FROM issues i JOIN projects p ON p.id = i.project_id JOIN statuses st ON st.id = i.status_id
		WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2"), issue, viewer, strings.Split(p["recipients"], ",")).
		Scan(&project, &key, &summary, &status, &targets)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil || len(targets) == 0 {
		return err
	}
	if len(targets) > 100 {
		return httpapi.Fail(400, "A rule action can tell at most 100 people.")
	}
	// Charge before filtering by private choices and access. The project is locked.
	if _, err = tx.Exec(ctx, `DELETE FROM automation_usage WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))
		AND used_at <= statement_timestamp() - interval '1 hour'`, r.project, viewer); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO automation_usage (project_id, targets)
		SELECT $1::bigint, $3::int WHERE $1 IN (SELECT visible_projects($2))
			AND (SELECT coalesce(sum(targets), 0) FROM automation_usage WHERE project_id = $1) + $3 <= 1000`, r.project, viewer, len(targets))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpapi.Fail(400, "Rules in this project can tell at most 1,000 people in an hour.")
	}
	origin := s.auth.Origin(&http.Request{Host: s.Hooks.Host})
	if origin == "http://" {
		origin = ""
	}
	message := expand(p["text"], key, summary, status, origin+"/browse/"+key)
	return notifications.Tell(ctx, tx, viewer, issue, targets, r.name, project, message)
}
