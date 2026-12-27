package workflows

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// draftContent is what a draft would change, as the table stores it.
type draftContent struct {
	Description string                    `json:"description"`
	Statuses    []api.WorkflowDraftStatus `json:"statuses"`
	Transitions []api.WorkflowTransitions `json:"transitions"`
	Mappings    []api.StatusMigration     `json:"statusMappings"`
}

// draftRoutes registers the operations for drafts. Only server administrators
// learn that there are any.
func draftRoutes(mux *http.ServeMux, a *auth.Service) {
	const path = "/rest/gidora/1/workflow/{id}/draft"
	handle := func(pattern string, body, publishing bool, run func(*catalog, *http.Request) (any, error)) {
		mux.HandleFunc(pattern, a.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !u.Administrator {
				return httpapi.Fail(403, "Only server administrators can do this.")
			}
			var sent json.RawMessage
			if body {
				var err error
				if sent, err = readBody(w, r); err != nil {
					return err
				}
			}
			var out any
			err := pgx.BeginFunc(r.Context(), a.DB, func(tx pgx.Tx) error {
				if r.Method != "GET" {
					if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
						return err
					}
				}
				c := newCatalog(r.Context(), tx, u)
				c.body = sent
				if r.Method != "GET" && !publishing {
					// Projects and issues don't notice a draft, so they stay unlocked.
					if err := c.lock(); err != nil {
						return err
					}
				}
				err := c.load(publishing)
				if err == nil {
					out, err = run(c, r)
				}
				return err
			})
			return answer(w, out, err)
		}))
	}
	handle("GET /rest/gidora/1/workflow-drafts", false, false, func(c *catalog, _ *http.Request) (any, error) { return c.drafts("") })
	handle("PUT "+path, true, false, func(c *catalog, r *http.Request) (any, error) { return c.saveDraft(r.PathValue("id")) })
	handle("DELETE "+path, false, false, func(c *catalog, r *http.Request) (any, error) {
		d, err := c.seenDraft(r.PathValue("id"), r.URL.Query().Get("revision"))
		if err != nil {
			return nil, err
		}
		return nil, c.dropDraft(d.WorkflowId)
	})
	handle("POST "+path+"/publish", true, true, func(c *catalog, r *http.Request) (any, error) { return nil, c.publish(r.PathValue("id")) })
}

// drafts reads the draft of a workflow, or all of them, with their problems.
func (c *catalog) drafts(id string) ([]api.WorkflowDraft, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT d.workflow_id::text,d.revision::text,d.base_version,d.content,d.changed_at,u.account_id,u.display_name
 FROM workflow_drafts d JOIN users u ON u.account_id=d.changed_by WHERE $1='' OR d.workflow_id::text=$1 ORDER BY d.workflow_id`, id)
	if err != nil {
		return nil, err
	}
	out := []api.WorkflowDraft{}
	out, err = pgx.AppendRows(out, rows, func(row pgx.CollectableRow) (d api.WorkflowDraft, err error) {
		var in draftContent
		err = row.Scan(&d.WorkflowId, &d.Revision, &d.BaseVersion, &in, &d.ChangedAt, &d.ChangedBy.AccountId, &d.ChangedBy.DisplayName)
		d.Description, d.Statuses, d.Transitions, d.StatusMappings = in.Description, in.Statuses, in.Transitions, in.Mappings
		return d, err
	})
	if err != nil || len(out) == 0 {
		return out, err
	}
	if err := c.loadNames(); err != nil {
		return nil, err
	}
	for n := range out {
		if out[n].Problems, err = c.check(out[n]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// seenDraft returns the draft of a workflow if it is still the one that the person saw.
func (c *catalog) seenDraft(id, revision string) (api.WorkflowDraft, error) {
	if revision == "" {
		return api.WorkflowDraft{}, httpapi.Invalid(map[string]string{"revision": "Send the revision that you read."})
	}
	all, err := c.drafts(id)
	switch {
	case err != nil:
		return api.WorkflowDraft{}, err
	case len(all) == 0:
		return api.WorkflowDraft{}, pgx.ErrNoRows
	case all[0].Revision != revision:
		return api.WorkflowDraft{}, httpapi.Fail(409, "Someone else changed the draft meanwhile.")
	}
	return all[0], nil
}

func (c *catalog) dropDraft(id string) error {
	_, err := c.tx.Exec(c.ctx, "DELETE FROM workflow_drafts WHERE workflow_id::text=$1", id)
	return err
}

func numeric(ref string) bool {
	_, err := strconv.Atoi(ref)
	return err == nil
}

func (c *catalog) saveDraft(id string) (any, error) {
	f := c.find(id)
	if f == nil {
		return nil, pgx.ErrNoRows
	}
	var in struct {
		api.WorkflowDraftChange
		Transitions []moveInput `json:"transitions"`
	}
	if json.Unmarshal(c.body, &in) != nil || len(in.Statuses) == 0 {
		return nil, bad("Send statuses and transitions.")
	}
	all, err := c.drafts(id)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 && in.Revision != nil || len(all) > 0 && value(in.Revision) != all[0].Revision {
		return nil, httpapi.Fail(409, "Someone else changed the draft meanwhile.")
	}
	base := in.BaseVersion
	if base == nil && len(all) > 0 {
		base = &all[0].BaseVersion
	}
	if base == nil || *base < 1 || *base > *f.Version.VersionNumber {
		return nil, httpapi.Invalid(map[string]string{"baseVersion": "Send the version of the workflow that you read."})
	}
	refs := []string{}
	for _, s := range in.Statuses {
		name := strings.TrimSpace(s.Name)
		// Like storeStatus, but only for what the draft itself chooses.
		if utf8.RuneCountInString(name) > 60 || strings.TrimFunc(name, unicode.IsDigit) == "" || !s.StatusCategory.Valid() || s.Seen != nil && !s.Seen.StatusCategory.Valid() {
			return nil, bad("Each status needs a statusCategory and a name of 1 to 60 characters that include a non-digit.")
		}
		// Only what looks like an ID can be a shared status.
		if s.StatusReference == "" || len(s.StatusReference) > 255 || slices.Contains(refs, s.StatusReference) || numeric(s.StatusReference) != (s.Seen != nil) {
			return nil, bad("Choose distinct statuses, and send seen for each one that isn't new.")
		}
		refs = append(refs, s.StatusReference)
	}
	mappings := value(in.StatusMappings)
	for n, m := range mappings {
		if m.OldStatusReference == "" || m.NewStatusReference == "" || slices.ContainsFunc(mappings[:n], func(x api.StatusMigration) bool { return x.OldStatusReference == m.OldStatusReference }) {
			return nil, bad("Map each removed status once.")
		}
	}
	if err := c.loadNames(); err != nil {
		return nil, err
	}
	// The problems are noted when the draft is read again.
	c.problems = &[]api.WorkflowDraftProblem{}
	moves, err := c.graph(in.Transitions, refs, func(ref string) string { return ref }, nil)
	if err != nil {
		return nil, err
	}
	content := draftContent{value(in.Description), in.Statuses, moves, slices.Concat([]api.StatusMigration{}, mappings)}
	if _, err = c.tx.Exec(c.ctx, `INSERT INTO workflow_drafts(workflow_id,base_version,content,changed_by) VALUES($1,$2,$3,$4)
 ON CONFLICT(workflow_id) DO UPDATE SET revision=gen_random_uuid(),base_version=$2,content=$3,changed_by=$4,changed_at=now()`,
		id, *base, content, c.user.AccountID); err != nil {
		return nil, err
	}
	if all, err = c.drafts(id); err != nil {
		return nil, err
	}
	return all[0], nil
}

// edited says whether the draft changes a shared status.
func edited(s api.WorkflowDraftStatus) bool {
	return s.Seen != nil && (strings.TrimSpace(s.Name) != s.Seen.Name || value(s.Description) != s.Seen.Description || string(s.StatusCategory) != string(s.Seen.StatusCategory))
}

// check finds what keeps a draft from being published. Call loadNames first.
func (c *catalog) check(d api.WorkflowDraft) ([]api.WorkflowDraftProblem, error) {
	c.problems = &[]api.WorkflowDraftProblem{}
	defer func() { c.problems = nil }()
	note := func(kind, ref string) {
		*c.problems = append(*c.problems, api.WorkflowDraftProblem{Type: api.WorkflowDraftProblemType(kind), StatusReference: &ref})
	}
	// The names as they would be stored: new statuses first, like when publishing.
	names := map[string]string{}
	for id, s := range c.statuses {
		names[id] = strings.ToLower(s.Name)
	}
	rename := func(s api.WorkflowDraftStatus) {
		name := strings.ToLower(strings.TrimSpace(s.Name))
		for id, taken := range names {
			if id != s.StatusReference && taken == name {
				note("statusName", s.StatusReference)
				return
			}
		}
		names[s.StatusReference] = name
	}
	refs := []string{}
	for _, s := range d.Statuses {
		refs = append(refs, s.StatusReference)
		if s.Seen == nil {
			rename(s)
		}
	}
	for _, s := range d.Statuses {
		if s.Seen == nil {
			continue
		}
		now, ok := c.statuses[s.StatusReference]
		switch category := categories[now.Category]; {
		case !ok:
			note("statusDeleted", s.StatusReference)
		case !edited(s) || strings.TrimSpace(s.Name) == now.Name && value(s.Description) == now.Description && string(s.StatusCategory) == category:
		case s.Seen.Name != now.Name || s.Seen.Description != now.Description || string(s.Seen.StatusCategory) != category:
			note("statusChanged", s.StatusReference)
		default:
			rename(s)
		}
	}
	data, err := json.Marshal(d.Transitions)
	if err != nil {
		return nil, err
	}
	moves, err := decode[[]moveInput](data)
	if err != nil {
		return nil, err
	}
	if _, err = c.graph(moves, refs, func(ref string) string { return ref }, nil); err != nil {
		return nil, err
	}
	return *c.problems, nil
}

// explain says in words what has to be repaired.
func explain(d api.WorkflowDraft) error {
	texts := []string{}
	for _, p := range d.Problems {
		var name string
		for _, s := range d.Statuses {
			if p.StatusReference != nil && s.StatusReference == *p.StatusReference {
				name = s.Name
			}
		}
		for _, m := range d.Transitions {
			if p.TransitionId != nil && *m.Id == *p.TransitionId {
				name = *m.Name
			}
		}
		text := map[api.WorkflowDraftProblemType]string{
			"statusDeleted": "the status %q was deleted",
			"statusName":    "another status is called %q",
			"statusChanged": "someone else changed the status %q",
			"unreachable":   "the status %q can't be reached",
			"screen":        "the screen of the move %q was deleted",
			"rule":          "a condition of the move %q names something that doesn't exist",
			"action":        "an action of the move %q isn't possible any more",
		}[p.Type]
		texts = append(texts, fmt.Sprintf(text, name))
	}
	return bad("Repair the draft first: " + strings.Join(texts, "; ") + ".")
}

// publish saves the draft as if someone had entered all of it just now.
func (c *catalog) publish(id string) error {
	in, err := decode[api.WorkflowDraftRevision](c.body)
	if err != nil {
		return err
	}
	d, err := c.seenDraft(id, in.Revision)
	if err != nil {
		return err
	}
	f := c.find(id)
	if d.BaseVersion != *f.Version.VersionNumber {
		return httpapi.Fail(409, "The workflow has changed since this draft was started.")
	}
	if len(d.Problems) > 0 {
		return explain(d)
	}
	added, uses, refs := []any{}, []any{}, []string{}
	edits := []api.WorkflowDraftStatus{}
	for _, s := range d.Statuses {
		refs = append(refs, s.StatusReference)
		uses = append(uses, map[string]any{"statusReference": s.StatusReference})
		if s.Seen == nil {
			added = append(added, map[string]any{"statusReference": s.StatusReference, "name": s.Name, "description": value(s.Description), "statusCategory": s.StatusCategory})
		} else if edited(s) {
			edits = append(edits, s)
		}
	}
	mappings := []any{}
	for _, m := range d.StatusMappings {
		// The workflow or the draft can have changed after someone chose this one.
		if slices.Contains(members(f), m.OldStatusReference) && !slices.Contains(refs, m.OldStatusReference) && slices.Contains(refs, m.NewStatusReference) {
			mappings = append(mappings, map[string]any{"oldStatusReference": m.OldStatusReference, "newStatusReference": m.NewStatusReference})
		}
	}
	data, err := json.Marshal(d.Transitions)
	if err != nil {
		return err
	}
	moves, err := decode[[]map[string]any](data)
	if err != nil {
		return err
	}
	for _, m := range moves {
		if m["transitionScreen"] == nil {
			// Left out, it would mean the screen of the published workflow.
			m["transitionScreen"] = nil
		}
	}
	c.body, err = json.Marshal(map[string]any{"statuses": added, "workflows": []any{map[string]any{
		"id": id, "version": map[string]any{"versionNumber": d.BaseVersion}, "description": d.Description,
		"statuses": uses, "transitions": moves, "defaultStatusMappings": mappings,
	}}})
	if err != nil {
		return err
	}
	if _, err = c.save(false); err != nil {
		return err
	}
	for _, s := range edits {
		if _, err = c.storeStatus(s.StatusReference, s.Name, value(s.Description), string(s.StatusCategory)); err != nil {
			return err
		}
	}
	if err := c.snapshot(id); err != nil {
		return err
	}
	return c.dropDraft(id)
}
