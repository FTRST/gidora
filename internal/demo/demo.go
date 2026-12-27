// Package demo fills a database with made-up people, projects and issues, so
// that people can try Gidora before they add anything of their own.
package demo

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/server"
)

// Reasons to leave a database alone.
var (
	ErrNotEmpty = errors.New("the demo needs an empty database, and this one already has accounts")
	ErrLoaded   = errors.New("this database already has the demo. To start it over, run gidora demo -reset. That replaces the accounts and projects but keeps roles")
	ErrNotDemo  = errors.New("this database wasn't filled by gidora demo, so it can't be reset")
	ErrOthers   = errors.New("this database has accounts that the demo didn't add, so it can't be reset")
)

// Load adds the demo to an empty database. With reset, it first deletes
// accounts and projects from a database with only demo accounts. Everyone in
// the demo gets the same password.
func Load(ctx context.Context, db *pgxpool.Pool, password string, reset bool) error {
	if err := prepare(ctx, db, reset); err != nil {
		return err
	}
	if err := fill(ctx, db, password); err != nil {
		return fmt.Errorf("the demo is incomplete, run gidora demo -reset to start it over: %w", err)
	}
	return nil
}

// prepare checks that the demo may be loaded, and leaves no accounts. The table
// demo_accounts marks the database as a demo. It isn't in the migrations, so
// a real installation doesn't have it. It is filled before the accounts are, so
// a demo that failed halfway can be reset.
func prepare(ctx context.Context, db *pgxpool.Pool, reset bool) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// The people of the demo sign in with a password.
		if _, err := tx.Exec(ctx, "UPDATE sign_in_settings SET passwords = true"); err != nil {
			return err
		}
		// The lock keeps out new accounts between the check and TRUNCATE.
		if _, err := tx.Exec(ctx, `LOCK TABLE users IN ACCESS EXCLUSIVE MODE;
			CREATE TABLE IF NOT EXISTS demo_accounts (email email_address PRIMARY KEY
				CHECK (email::text COLLATE "C" = lower(email::text)));
			CREATE OR REPLACE TRIGGER lowercase_email BEFORE INSERT OR UPDATE OF email ON demo_accounts
				FOR EACH ROW EXECUTE FUNCTION lowercase_email()`); err != nil {
			return err
		}
		var loaded, used, others bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM demo_accounts), EXISTS (SELECT 1 FROM users),
			EXISTS (SELECT 1 FROM users WHERE email::text NOT IN (SELECT email::text FROM demo_accounts))`).Scan(&loaded, &used, &others); err != nil {
			return err
		}
		switch {
		case !reset && loaded:
			return ErrLoaded
		case !reset && used:
			return ErrNotEmpty
		case reset && !loaded:
			return ErrNotDemo
		case reset && others:
			return ErrOthers
		}
		if reset {
			// Roles, statuses and permission schemes survive a reset. Only what a
			// scheme grants to the accounts themselves goes with them.
			if _, err := tx.Exec(ctx, "DELETE FROM security_members WHERE account_id IS NOT NULL"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM permission_grants WHERE account_id IS NOT NULL"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "TRUNCATE users, demo_accounts RESTART IDENTITY CASCADE"); err != nil {
				return err
			}
		}
		for _, p := range people {
			if _, err := tx.Exec(ctx, "INSERT INTO demo_accounts (email) VALUES ($1)", p.Email); err != nil {
				return err
			}
		}
		return nil
	})
}

// fill creates the content through the API, so that it follows the same rules
// as everything else and doesn't depend on the tables.
func fill(ctx context.Context, db *pgxpool.Pool, password string) error {
	site, err := server.New(server.Config{App: embed.FS{}, DB: db})
	if err != nil {
		return err
	}
	ids, clients := map[string]string{}, map[string]*client{}
	for _, p := range people {
		if ids[p.Email], err = auth.AddUser(ctx, db, p, password); err != nil {
			return err
		}
		// Their addresses are made up.
		if _, err := db.Exec(ctx, "UPDATE users SET email_notifications = false WHERE account_id = $1", ids[p.Email]); err != nil {
			return err
		}
		c := &client{site: site}
		if err := c.send(ctx, "POST", "/rest/gidora/1/session", object{"email": p.Email, "password": password}, nil); err != nil {
			return err
		}
		clients[p.Email] = c
	}
	// The default scheme may no longer allow the default role the actions in the demo.
	var role string
	if err := db.QueryRow(ctx, `SELECT r.name FROM roles r
		JOIN permission_grants g ON g.role_id = r.id AND g.scheme_id = default_permission_scheme()
		GROUP BY r.id HAVING array_agg(g.permission) @> ARRAY['BROWSE_PROJECTS', 'CREATE_ISSUES', 'EDIT_ISSUES',
			'ASSIGN_ISSUES', 'ASSIGNABLE_USER', 'ADD_COMMENTS', 'TRANSITION_ISSUES', 'SCHEDULE_ISSUES']
		ORDER BY count(*), r.position LIMIT 1`).Scan(&role); err != nil {
		return err
	}
	for _, p := range projects {
		admin := clients[ada]
		var created struct{ ID int64 }
		if err := admin.send(ctx, "POST", "/rest/api/3/project", object{
			"key": p.key, "name": p.name, "description": p.description, "leadAccountId": ids[p.lead],
		}, &created); err != nil {
			return err
		}
		for _, member := range p.members {
			if err := admin.send(ctx, "PUT", "/rest/gidora/1/project/"+p.key+"/member/"+ids[member]+"?role="+url.QueryEscape(role), nil, nil); err != nil {
				return err
			}
		}
		for _, c := range p.components {
			if err := admin.send(ctx, "POST", "/rest/api/3/component", object{
				"project": p.key, "name": c.name, "description": c.description, "leadAccountId": ids[c.lead], "assigneeType": "COMPONENT_LEAD",
			}, nil); err != nil {
				return err
			}
		}
		for _, v := range p.versions {
			if err := admin.send(ctx, "POST", "/rest/api/3/version", object{
				"projectId": created.ID, "name": v.name, "description": v.description, "released": v.released,
				"startDate": day(v.start), "releaseDate": day(v.release),
			}, nil); err != nil {
				return err
			}
		}
		var boards struct{ Values []struct{ ID int } }
		if err := admin.send(ctx, "GET", "/rest/agile/1.0/board?projectKeyOrId="+p.key, nil, &boards); err != nil {
			return err
		}
		if len(boards.Values) == 0 {
			return fmt.Errorf("%s has no board", p.key)
		}
		var types struct {
			IssueTypes []struct {
				ID, Name       string
				HierarchyLevel int
			}
			DefaultIssueTypeID string
		}
		if err := admin.send(ctx, "GET", "/rest/api/3/issue/createmeta/"+p.key+"/issuetypes?maxResults=200", nil, &types); err != nil {
			return err
		}
		// The types can have been renamed since an earlier demo.
		kinds, levels := map[string]string{}, map[int]string{}
		for _, t := range types.IssueTypes {
			if t.HierarchyLevel != metadata.StandardLevel {
				levels[t.HierarchyLevel] = t.ID
				continue
			}
			kinds[t.Name] = t.ID
		}
		backlog := fmt.Sprintf("/rest/agile/1.0/backlog/%d/issue", boards.Values[0].ID)
		for _, i := range p.issues {
			var created struct{ ID string }
			kind := cmp.Or(kinds[i.kind], types.DefaultIssueTypeID)
			if i.level != metadata.StandardLevel {
				// Someone can have deleted these types. Then the project does without.
				if kind = levels[i.level]; kind == "" {
					continue
				}
			}
			if err := clients[i.reporter].send(ctx, "POST", "/rest/api/3/issue", object{"fields": i.fields(p.key, kind, ids)}, &created); err != nil {
				return fmt.Errorf("%q: %w", i.summary, err)
			}
			for _, number := range i.epicOf {
				child := fmt.Sprintf("/rest/api/3/issue/%s-%d", p.key, number)
				if err := clients[i.reporter].send(ctx, "PUT", child, object{"fields": object{"parent": object{"id": created.ID}}}, nil); err != nil {
					return fmt.Errorf("%q: %w", i.summary, err)
				}
			}
			for _, said := range i.comments {
				body := object{"body": object{"type": "doc", "version": 1, "content": said.text}}
				if err := clients[said.author].send(ctx, "POST", "/rest/api/3/issue/"+created.ID+"/comment", body, nil); err != nil {
					return fmt.Errorf("%q: %w", i.summary, err)
				}
			}
			if !i.backlog && i.status == "" {
				continue
			}
			client := clients[i.reporter]
			path := "/rest/api/3/issue/" + created.ID
			type status struct {
				StatusCategory struct{ Key metadata.Category }
			}
			var current struct{ Fields struct{ Status status } }
			if err := client.send(ctx, "GET", path, nil, &current); err != nil {
				return err
			}
			category := current.Fields.Status.StatusCategory.Key
			if i.backlog && category == metadata.ToDo {
				if err := client.send(ctx, "POST", backlog, object{"issues": []string{created.ID}}, nil); err != nil {
					return err
				}
			}
			if i.status == "" || i.status == category {
				continue
			}
			var offered struct {
				Transitions []struct {
					ID string
					To status
				}
			}
			if err := client.send(ctx, "GET", path+"/transitions", nil, &offered); err != nil {
				return err
			}
			for _, move := range offered.Transitions {
				if move.To.StatusCategory.Key == i.status {
					if err := client.send(ctx, "POST", path+"/transitions", object{"transition": object{"id": move.ID}}, nil); err != nil {
						return err
					}
					break
				}
			}
		}
		if err := p.link(ctx, clients[p.lead]); err != nil {
			return err
		}
	}
	return nil
}

func (p project) link(ctx context.Context, lead *client) error {
	for _, l := range p.links {
		// Kinds survive a reset, and someone can have deleted this one.
		var kind object
		if err := lead.send(ctx, "GET", "/rest/api/3/issueLinkType/"+l.kind, nil, &kind); err != nil {
			continue
		}
		if err := lead.send(ctx, "POST", "/rest/api/3/issueLink", object{
			"type":         object{"id": l.kind},
			"inwardIssue":  object{"key": fmt.Sprintf("%s-%d", p.key, l.from)},
			"outwardIssue": object{"key": fmt.Sprintf("%s-%d", p.key, l.to)},
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

// day returns the date some days from today, or nothing for 0.
func day(days int) string {
	if days == 0 {
		return ""
	}
	return time.Now().AddDate(0, 0, days).Format(time.DateOnly)
}

func (i issue) fields(project, kind string, ids map[string]string) object {
	fields := object{
		"project": object{"key": project}, "issuetype": object{"id": kind},
		"summary": i.summary, "labels": append([]string{}, i.labels...),
	}
	if i.parent != 0 {
		fields["parent"] = object{"key": fmt.Sprintf("%s-%d", project, i.parent)}
	}
	for field, names := range map[string][]string{"components": i.components, "versions": i.affects, "fixVersions": i.fixedIn} {
		if names == nil {
			continue
		}
		var named []object
		for _, name := range names {
			named = append(named, object{"name": name})
		}
		fields[field] = named
	}
	if i.priority != "" {
		fields["priority"] = object{"name": i.priority}
	}
	if i.assignee != "" {
		fields["assignee"] = object{"accountId": ids[i.assignee]}
	}
	if due := day(i.due); due != "" {
		fields["duedate"] = due
	}
	if i.text != nil {
		fields["description"] = object{"type": "doc", "version": 1, "content": i.text}
	}
	return fields
}

// client calls the server inside this process as one person.
type client struct {
	site    http.Handler
	cookies []*http.Cookie
}

// send fails unless the request succeeds. It keeps the cookies it gets, and
// reads the body into answer unless that is nil.
func (c *client) send(ctx context.Context, method, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for _, cookie := range c.cookies {
		r.AddCookie(cookie)
	}
	w := &recorder{header: http.Header{}, status: http.StatusOK}
	c.site.ServeHTTP(w, r)
	if w.status >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, w.status, strings.TrimSpace(w.body.String()))
	}
	c.cookies = append(c.cookies, (&http.Response{Header: w.header}).Cookies()...)
	if answer == nil {
		return nil
	}
	return json.Unmarshal(w.body.Bytes(), answer)
}

// recorder keeps an answer. The one in net/http/httptest would add a flag for
// tests to the program.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *recorder) Header() http.Header            { return w.header }
func (w *recorder) WriteHeader(status int)         { w.status = status }
func (w *recorder) Write(data []byte) (int, error) { return w.body.Write(data) }
