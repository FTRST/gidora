// Package automation changes issues by itself, as the rules of a project say.
// Package events fills the queue. This one has the operations to manage rules,
// and carries them out.
package automation

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/rules"
	"github.com/occupysaas/gidora/internal/search"
	"github.com/occupysaas/gidora/internal/webhooks"
)

const mostRules = 20 // of a project

// Service manages the rules of projects and carries them out.
type Service struct {
	DB    *pgxpool.Pool
	Hooks *webhooks.Service

	auth     *auth.Service
	projects *projects.Service
	issues   *issues.Service
}

// Routes adds the operations. Run it before Run.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service, projectList *projects.Service, issueList *issues.Service) {
	s.auth, s.projects, s.issues = accounts, projectList, issueList
	const path = "/rest/gidora/1/project/{projectIdOrKey}/rule"
	mux.HandleFunc("GET "+path, accounts.Require(s.list))
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.change))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
	mux.HandleFunc("GET "+path+"/{id}/runs", accounts.Require(s.runs))
	mux.HandleFunc("POST "+path+"/{id}/try", accounts.Require(s.try))
	mux.HandleFunc("GET "+path+"-fields", accounts.Require(s.fields))
}

var notFound = httpapi.Fail(http.StatusNotFound, "The rule was not found.")

// rule is one as stored. It acts for person.
type rule struct {
	id, project      int64
	name, event, jql string
	schedule         *api.AutomationSchedule
	nextRun          *time.Time
	actions          []rules.Action
	active           bool
	stopped, problem *string
	version          int32
	created, changed time.Time
	person           auth.User
}

// read returns rules. The caller has checked that viewer may administer the
// project.
func read(ctx context.Context, tx pgx.Tx, viewer string, project int64, more string, args ...any) ([]rule, error) {
	rows, err := tx.Query(ctx, columns+`
		WHERE r.project_id = $1 AND r.project_id IN (SELECT visible_projects($2)) `+more, append([]any{project, viewer}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

const columns = `SELECT r.id, r.project_id, r.name, r.event, r.jql, r.actions, r.active, r.stopped, r.problem, r.version, r.created_at, r.changed_at, r.schedule, r.next_run, ` + auth.Columns + `
		FROM automation_rules r JOIN users u ON u.account_id = r.actor`

func scan(row pgx.CollectableRow) (r rule, err error) {
	p := &r.person
	err = row.Scan(&r.id, &r.project, &r.name, &r.event, &r.jql, &r.actions, &r.active, &r.stopped, &r.problem, &r.version, &r.created, &r.changed, &r.schedule, &r.nextRun,
		&p.AccountID, &p.Email, &p.DisplayName, &p.Administrator, &p.Active, &p.TimeZone)
	return r, err
}

// find returns the rule that r names.
func find(r *http.Request, tx pgx.Tx, u auth.User, project int64) (rule, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return rule{}, notFound
	}
	found, err := read(r.Context(), tx, u.AccountID, project, "AND r.id = $3", id)
	if err != nil {
		return rule{}, err
	}
	if len(found) == 0 {
		return rule{}, notFound
	}
	return found[0], nil
}

// show returns rules in the API's format. A query can name something that not
// every administrator of the project may know about.
func (s *Service) show(r *http.Request, tx pgx.Tx, u auth.User, found ...rule) ([]api.AutomationRule, error) {
	queries := make([]string, len(found))
	for n, f := range found {
		queries[n] = f.jql
	}
	readable, err := search.Readable(r.Context(), tx, u, queries)
	if err != nil {
		return nil, err
	}
	out := make([]api.AutomationRule, len(found))
	for n, f := range found {
		if f.nextRun != nil {
			f.nextRun = new(f.nextRun.UTC())
		}
		out[n] = api.AutomationRule{
			Id: strconv.FormatInt(f.id, 10), Name: f.name, Event: api.AutomationEvent(f.event), Actions: []api.AutomationAction{},
			Schedule: f.schedule, NextRun: f.nextRun, Active: f.active, Stopped: (*api.AutomationRuleStopped)(f.stopped), Problem: f.problem,
			Person: f.person.API(s.auth.Origin(r), u), Version: f.version, Created: f.created.UTC(), Changed: f.changed.UTC(),
		}
		for _, a := range f.actions {
			if a.Key == rules.Request {
				address := a.Parameters["url"]
				a.Parameters = map[string]string{"host": host(address)}
				if u.Administrator {
					a.Parameters = map[string]string{"url": address}
				}
			}
			out[n].Actions = append(out[n].Actions, api.AutomationAction{RuleKey: api.AutomationActionRuleKey(a.Key), Parameters: a.Parameters})
		}
		if f.shown(u, readable[n]) {
			out[n].Jql = &f.jql
			continue
		}
		out[n].JqlHidden = new(true)
		if f.stopped != nil && *f.stopped == "invalidQuery" {
			out[n].Problem = nil // it can repeat a part of the query
		}
	}
	return out, nil
}

// shown says whether u may read the query of the rule.
func (r rule) shown(u auth.User, readable bool) bool {
	return r.jql == "" || readable || r.person.AccountID == u.AccountID || access.Administer.Allows(u.Administrator, nil)
}

// administer runs do for someone who may administer the project that r names.
// If lock is set, nobody else changes the rules or the issues of the project
// meanwhile, and none of its rules runs.
func (s *Service) administer(r *http.Request, u auth.User, lock bool, do func(tx pgx.Tx, project int64, grants access.Grants) error) error {
	ctx := r.Context()
	p, err := s.projects.Find(ctx, u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if lock {
			if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
				return err
			}
		}
		if lock {
			grants, err := access.Require(ctx, tx, u.AccountID, p.ID, access.AdministerProjects)
			if err != nil {
				return err
			}
			return do(tx, p.ID, grants)
		}
		var keys []string
		if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM project_permissions
			WHERE project_id = $1 AND account_id = $2 AND project_id IN (SELECT visible_projects($2)))`, p.ID, u.AccountID).Scan(&keys); err != nil {
			return err
		}
		if !access.AdministerProjects.Allows(u.Administrator, keys) {
			return access.Forbidden
		}
		return do(tx, p.ID, access.Grants{})
	})
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out []api.AutomationRule
	err := s.administer(r, u, false, func(tx pgx.Tx, project int64, _ access.Grants) error {
		found, err := read(r.Context(), tx, u.AccountID, project, "ORDER BY lower(r.name), r.id")
		if err != nil {
			return err
		}
		out, err = s.show(r, tx, u, found...)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out []api.AutomationRule
	err := s.administer(r, u, false, func(tx pgx.Tx, project int64, _ access.Grants) error {
		found, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		out, err = s.show(r, tx, u, found)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out[0])
	return nil
}

// apply sets what in names. The version and what needs the database are checked
// elsewhere.
func (r *rule) apply(in api.AutomationRuleChange) map[string]string {
	errs := map[string]string{}
	if in.Name != nil {
		r.name = strings.TrimSpace(*in.Name)
		if r.name == "" || utf8.RuneCountInString(r.name) > 100 || strings.ContainsFunc(r.name, unicode.IsControl) {
			errs["name"] = "Enter a name of up to 100 characters."
		}
	}
	if in.Event != nil {
		r.event = string(*in.Event)
		switch r.event {
		case "created", "changed", "moved", "commented":
			r.schedule = nil
		case "scheduled":
		default:
			errs["event"] = "Choose created, changed, moved, commented or scheduled."
		}
	}
	if in.Schedule != nil {
		r.schedule = in.Schedule
	}
	if in.Jql != nil {
		r.jql = strings.TrimSpace(*in.Jql)
		if strings.ContainsRune(r.jql, 0) {
			errs["jql"] = "Remove null characters."
		}
	}
	if in.Actions != nil {
		r.actions = nil
		for _, a := range *in.Actions {
			if a.Parameters == nil {
				a.Parameters = map[string]string{}
			}
			r.actions = append(r.actions, rules.Action{Key: string(a.RuleKey), Parameters: a.Parameters})
		}
		if n := len(r.actions); n == 0 || n > mostActions {
			errs["actions"] = "Choose 1 to 10 actions."
		}
	}
	if in.Active != nil {
		r.active = *in.Active
	}
	r.setNext(time.Now(), errs)
	return errs
}

// check refuses a rule that couldn't work for its person now.
func (s *Service) check(ctx context.Context, tx pgx.Tx, r rule, grants access.Grants) error {
	if r.requests() && !grants.Can(access.Administer) {
		return requestsOnly
	}
	if lacking := r.lacks(grants); lacking != "" {
		return httpapi.Invalid(map[string]string{"actions": "You don’t have the permission “" + lacking.Name() + "” in the whole project, and a rule does nothing that you can’t do."})
	}
	errs := map[string]string{}
	message, err := s.checkActions(ctx, tx, r.person, r.project, r.actions)
	if err != nil {
		return err
	}
	if message != "" {
		errs["actions"] = message
	}
	if r.jql != "" {
		if message, err = search.Check(ctx, tx, r.person, r.jql); err != nil {
			return err
		}
		if message != "" {
			errs["jql"] = message
		}
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	return nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.NewAutomationRule](w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out []api.AutomationRule
	err = s.administer(r, u, true, func(tx pgx.Tx, project int64, grants access.Grants) error {
		n := rule{project: project, active: true, person: u}
		if errs := n.apply(api.AutomationRuleChange{Name: &in.Name, Event: &in.Event, Schedule: in.Schedule, Jql: in.Jql, Actions: &in.Actions, Active: in.Active}); len(errs) > 0 {
			return httpapi.Invalid(errs)
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM automation_rules WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))", project, u.AccountID).Scan(&count); err != nil {
			return err
		}
		if count >= mostRules {
			return httpapi.Fail(http.StatusConflict, "A project can have at most 20 rules. Delete one first.")
		}
		if err := s.check(ctx, tx, n, grants); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO automation_rules (project_id, name, event, jql, actions, actor, active, schedule, next_run)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9 WHERE $1::bigint IN (SELECT visible_projects($6)) RETURNING id`,
			project, n.name, n.event, n.jql, n.actions, u.AccountID, n.active, n.schedule, n.nextRun).Scan(&n.id); err != nil {
			return err
		}
		r.SetPathValue("id", strconv.FormatInt(n.id, 10))
		n, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		out, err = s.show(r, tx, u, n)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, out[0])
	return nil
}

func (s *Service) change(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.AutomationRuleChange](w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var out []api.AutomationRule
	err = s.administer(r, u, true, func(tx pgx.Tx, project int64, grants access.Grants) error {
		before, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		if in.Version != before.version {
			return httpapi.Fail(http.StatusConflict, "Someone else changed this rule. Load it again.")
		}
		after := before
		if errs := after.apply(in); len(errs) > 0 {
			return httpapi.Invalid(errs)
		}
		if in.Active != nil && !*in.Active && in.Name == nil && in.Event == nil && in.Schedule == nil && in.Jql == nil && in.Actions == nil {
			// Anyone who administers the project can stop a rule, whatever is wrong with it.
			_, err = tx.Exec(ctx, `UPDATE automation_rules SET active = false, next_run = NULL, version = version + 1, changed_at = now()
				WHERE id = $1 AND project_id IN (SELECT visible_projects($2))`, after.id, u.AccountID)
		} else {
			if before.requests() && !grants.Can(access.Administer) {
				return requestsOnly
			}
			if in.Actions != nil && before.requests() {
				after.keepSecrets(before)
			}
			after.person = u
			if in.Jql == nil {
				readable, err := search.Readable(ctx, tx, u, []string{before.jql})
				if err != nil {
					return err
				}
				if !before.shown(u, readable[0]) {
					return httpapi.Invalid(map[string]string{"jql": "The rule would act for you, and its condition names something that you can’t see. Enter another condition."})
				}
			}
			if err := s.check(ctx, tx, after, grants); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE automation_rules SET name = $2, event = $3, jql = $4, actions = $5, actor = $6, active = $7, schedule = $8, next_run = $9,
				stopped = NULL, problem = NULL, failures = 0, version = version + 1, changed_at = now()
				WHERE id = $1 AND project_id IN (SELECT visible_projects($6))`,
				after.id, after.name, after.event, after.jql, after.actions, u.AccountID, after.active, after.schedule, after.nextRun)
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM automation_requests WHERE rule_id = $1 AND $2::bigint IN (SELECT visible_projects($3))`, after.id, project, u.AccountID); err != nil {
			return err
		}
		if !after.active || after.event != before.event || before.schedule != nil {
			if err := drop(ctx, tx, after.id); err != nil {
				return err
			}
		}
		if after, err = find(r, tx, u, project); err != nil {
			return err
		}
		if out, err = s.show(r, tx, u, after); err != nil {
			return err
		}
		if before.person.AccountID != after.person.AccountID {
			out[0].TakenOver = new(true)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out[0])
	return nil
}

// drop forgets the events that a rule still has to look at.
func drop(ctx context.Context, tx pgx.Tx, rule int64) error {
	_, err := tx.Exec(ctx, "DELETE FROM automation_events WHERE rule_id = $1", rule)
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.administer(r, u, true, func(tx pgx.Tx, project int64, _ access.Grants) error {
		found, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM automation_rules WHERE id = $1", found.id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) runs(w http.ResponseWriter, r *http.Request, u auth.User) error {
	start, size, err := httpapi.Page(r.URL.Query(), 20, keepRuns)
	if err != nil {
		return err
	}
	ctx := r.Context()
	out := api.AutomationRuns{StartAt: start, MaxResults: size}
	err = s.administer(r, u, false, func(tx pgx.Tx, project int64, _ access.Grants) error {
		found, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		// The total must not tell about runs that are left out.
		from := " FROM automation_runs n JOIN issues i ON i.id = n.issue_id JOIN projects p ON p.id = i.project_id WHERE n.rule_id = $1 AND " + access.VisibleIssue("i", "$2")
		if err := tx.QueryRow(ctx, "SELECT count(*)"+from, found.id, u.AccountID).Scan(&out.Total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT n.id::text, n.ran_at, i.id::text, p.key || '-' || i.number, n.action, n.problem, n.queued,
			CASE WHEN n.limited_by IS NOT NULL AND cardinality(n.limited_by) = (
				SELECT count(*) FROM issues m WHERE m.id = ANY(n.limited_by) AND `+access.VisibleIssue("m", "$2")+`) THEN true END`+from+" ORDER BY n.id DESC LIMIT $3 OFFSET $4",
			found.id, u.AccountID, size, start)
		if err != nil {
			return err
		}
		out.Values, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.AutomationRun, err error) {
			err = row.Scan(&v.Id, &v.Time, &v.Issue.Id, &v.Issue.Key, &v.Action, &v.Problem, &v.Queued, &v.Limited)
			v.Time = v.Time.UTC()
			return v, err
		})
		return err
	})
	if err != nil {
		return err
	}
	out.IsLast = start+int64(len(out.Values)) >= out.Total
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

var errTried = errors.New("a trial leaves nothing behind")

// try does what the rule would do, for u, and undoes it.
func (s *Service) try(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.TryAutomationRuleJSONBody](w, r)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), runTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	out := api.AutomationTrial{Changes: []api.ChangeDetails{}}
	err = s.administer(r, u, true, func(tx pgx.Tx, project int64, grants access.Grants) error {
		found, err := find(r, tx, u, project)
		if err != nil {
			return err
		}
		readable, err := search.Readable(ctx, tx, u, []string{found.jql})
		if err != nil {
			return err
		}
		if !found.shown(u, readable[0]) {
			return httpapi.Fail(http.StatusConflict, "The condition of this rule names something that you can’t see, so you can’t try it.")
		}
		var issueID int64
		if found.schedule == nil {
			if in.Issue == nil || strings.ContainsRune(*in.Issue, 0) {
				return httpapi.Invalid(map[string]string{"issue": "Choose an issue."})
			}
			issue, err := issues.Find(request(ctx, *in.Issue), tx, u)
			if err != nil {
				return err
			}
			if issue.ProjectID != project {
				return httpapi.Fail(http.StatusNotFound, "The issue was not found.")
			}
			issueID = issue.ID
		}
		found.person = u
		if err := s.check(ctx, tx, found, grants); err != nil {
			problem, known := explain(err)
			if !known {
				return err
			}
			out.Problem = &problem
			return errTried
		}
		if found.schedule != nil {
			err := scheduledTrial(ctx, tx, found, &out)
			if out.Matches {
				found.previewMessages(&out)
			}
			return err
		}
		out.Matches = true
		if found.jql != "" {
			var problem string
			if out.Matches, problem, err = search.Match(ctx, tx, u, found.jql, issueID); err != nil {
				return err
			}
			if problem != "" {
				out.Problem = &problem
			}
		}
		if !out.Matches {
			return errTried
		}
		if err := s.preview(ctx, tx, found, issueID, &out); err != nil {
			return err
		}
		return errTried
	})
	if !errors.Is(err, errTried) {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
