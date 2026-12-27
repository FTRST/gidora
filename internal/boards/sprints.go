package boards

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

const (
	maxSprintName = 255
	maxSprintGoal = 1000
)

// SprintRoutes adds the sprint operations.
func (s *Service) SprintRoutes(mux *http.ServeMux) {
	const sprints = "/rest/agile/1.0/sprint"
	const one = sprints + "/{sprintId}"
	const own = "/rest/gidora/1/sprint/{sprintId}"
	mux.HandleFunc("GET "+path+"/{boardId}/sprint", s.Auth.Require(s.sprints))
	mux.HandleFunc("POST "+sprints, s.Auth.Require(s.createSprint))
	mux.HandleFunc("GET "+one, s.Auth.Require(s.getSprint))
	mux.HandleFunc("POST "+one, s.Auth.Require(s.updateSprint(false)))
	mux.HandleFunc("PUT "+one, s.Auth.Require(s.updateSprint(true)))
	mux.HandleFunc("DELETE "+one, s.Auth.Require(s.deleteSprint))
	mux.HandleFunc("POST "+one+"/swap", s.Auth.Require(s.swapSprint))
	mux.HandleFunc("POST "+one+"/issue", s.Auth.Require(s.moveToSprint))
	mux.HandleFunc("GET /rest/software/1.0/sprint/{sprintId}/issue", s.Auth.Require(s.sprintIssues))
	mux.HandleFunc("GET "+own+"/counts", s.Auth.Require(s.sprintCounts))
	mux.HandleFunc("GET "+own+"/report", s.Auth.Require(s.sprintReport))
	mux.HandleFunc("POST "+own+"/complete", s.Auth.Require(s.completeSprint))
	const project = "/rest/gidora/1/project/{projectIdOrKey}"
	mux.HandleFunc("GET "+project+"/closed-sprints", s.Auth.Require(s.closedSprints))
	mux.HandleFunc("GET "+project+"/backlog-settings", s.Auth.Require(s.backlogSettings))
	mux.HandleFunc("PUT "+project+"/backlog-settings", s.Auth.Require(s.setBacklogSettings))
}

func (s *Service) sprints(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	states := []string{}
	for _, state := range strings.Split(strings.Join(q["state"], ","), ",") {
		if state = strings.TrimSpace(state); state == "" {
			continue
		}
		if !api.SprintState(state).Valid() {
			return httpapi.Fail(http.StatusBadRequest, "state must be future, active or closed.")
		}
		states = append(states, state)
	}
	const where = "AND s.project_id = $2 AND (cardinality($3::text[]) = 0 OR s.state::text = ANY($3))"
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*) FROM sprints s WHERE s.project_id IN (SELECT visible_projects($1)) "+where,
		u.AccountID, b.ProjectID, states).Scan(&total); err != nil {
		return err
	}
	found, err := issues.ReadSprints(r.Context(), s.DB, u, where+" ORDER BY s.state, "+issues.SprintOrder+" LIMIT $4 OFFSET $5", b.ProjectID, states, size, start)
	if err != nil {
		return err
	}
	values := make([]api.Sprint, len(found))
	for i, sprint := range found {
		values[i] = sprint.API(s.Auth.Origin(r))
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"values": values, "startAt": start, "maxResults": size, "total": total, "isLast": start+int64(len(values)) >= total})
	return nil
}

func (s *Service) findSprint(r *http.Request, u auth.User) (issues.Sprint, error) {
	id, err := strconv.ParseInt(r.PathValue("sprintId"), 10, 64)
	if err != nil {
		return issues.Sprint{}, issues.ErrNoSprint
	}
	return oneSprint(issues.ReadSprints(r.Context(), s.DB, u, "AND s.id = $2", id))
}

func oneSprint(found []issues.Sprint, err error) (issues.Sprint, error) {
	if err == nil && len(found) == 0 {
		err = issues.ErrNoSprint
	}
	if err != nil {
		return issues.Sprint{}, err
	}
	return found[0], nil
}

// change runs fn with the sprint that r names, locked with its project. That
// keeps every issue of the project where it is until the transaction ends.
func (s *Service) change(r *http.Request, u auth.User, fn func(context.Context, pgx.Tx, issues.Sprint) error) error {
	found, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, found.ProjectID, access.ManageSprints); err != nil {
			return err
		}
		sprint, err := oneSprint(issues.ReadSprints(ctx, tx, u, "AND s.id = $2 FOR UPDATE OF s", found.ID))
		if err != nil {
			return err
		}
		return fn(ctx, tx, sprint)
	})
}

func (s *Service) getSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, sprint.API(s.Auth.Origin(r)))
	return nil
}

func (s *Service) createSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	var id int64
	if json.Unmarshal(body["originBoardId"], &id) != nil || id == 0 {
		return httpapi.Invalid(map[string]string{"originBoardId": "Choose a board."})
	}
	b, err := s.byID(r.Context(), u, id)
	if err != nil {
		return err
	}
	delete(body, "state")
	sprint := issues.Sprint{ProjectID: b.ProjectID, BoardID: b.ID, State: api.SprintStateFuture}
	if err := apply(&sprint, body, true); err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, b.ProjectID, access.ManageSprints); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO sprints (project_id, name, goal, start_at, end_at, board_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id",
			b.ProjectID, sprint.Name, sprint.Goal, sprint.Start, sprint.End, b.ID).Scan(&sprint.ID); err != nil {
			return err
		}
		return events.Queue(ctx, tx, events.Event{Kind: events.SprintCreated, Actor: u.AccountID, Sprint: sprint.ID})
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, sprint.API(s.Auth.Origin(r)))
	return nil
}

// apply makes the changes that body asks for. A full update clears what body
// leaves out, except the state. Unknown and read-only fields are ignored.
func apply(sprint *issues.Sprint, body map[string]json.RawMessage, full bool) error {
	errs := map[string]string{}
	// text returns false if the value stays as it is.
	text := func(field string) (string, bool) {
		value, sent := body[field]
		var out *string
		if json.Unmarshal(value, &out) != nil && sent {
			errs[field] = "Send text."
			return "", false
		}
		if out == nil {
			return "", sent || full
		}
		return strings.TrimSpace(*out), true
	}
	if name, changed := text("name"); changed {
		if name == "" || utf8.RuneCountInString(name) > maxSprintName || strings.ContainsAny(name, "\r\n\x00") {
			errs["name"] = "Give the sprint a name of 1 to 255 characters on one line."
		}
		sprint.Name = name
	}
	if goal, changed := text("goal"); changed {
		if utf8.RuneCountInString(goal) > maxSprintGoal || strings.ContainsRune(goal, 0) {
			errs["goal"] = "Use at most 1,000 characters for the goal, without zero bytes."
		}
		sprint.Goal = goal
	}
	if sprint.State != api.SprintStateClosed {
		for field, target := range map[string]**time.Time{"startDate": &sprint.Start, "endDate": &sprint.End} {
			value, changed := text(field)
			if !changed {
				continue
			}
			*target = nil
			if value != "" {
				when, err := readTime(value)
				if err != nil {
					errs[field] = "Use a time such as 2027-01-31T09:00:00.000Z."
				}
				*target = &when
			}
		}
		var board *int64
		if value, sent := body["originBoardId"]; sent && (json.Unmarshal(value, &board) != nil || board != nil && *board != sprint.BoardID) {
			errs["originBoardId"] = "A sprint stays on its board."
		}
	}
	if len(errs) == 0 && sprint.Start != nil && sprint.End != nil && !sprint.End.After(*sprint.Start) {
		errs["endDate"] = "The sprint must end after it starts."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	return nil
}

// readTime also accepts +0000, which other operations write.
func readTime(text string) (time.Time, error) {
	when, err := time.Parse(time.RFC3339, text)
	if err != nil {
		when, err = time.Parse("2006-01-02T15:04:05-0700", text)
	}
	return when, err
}

func (s *Service) updateSprint(full bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		body, err := httpapi.Read[map[string]json.RawMessage](w, r)
		if err != nil {
			return err
		}
		var state *api.SprintState
		if value, sent := body["state"]; sent && json.Unmarshal(value, &state) != nil {
			return httpapi.Invalid(map[string]string{"state": "Use future, active or closed."})
		}
		var out issues.Sprint
		err = s.change(r, u, func(ctx context.Context, tx pgx.Tx, sprint issues.Sprint) error {
			before := sprint.State
			if err := apply(&sprint, body, full); err != nil {
				return err
			}
			if state != nil {
				sprint.State = *state
			}
			starts, ends := before == api.SprintStateFuture && sprint.State == api.SprintStateActive, before == api.SprintStateActive && sprint.State == api.SprintStateClosed
			if !starts && !ends && sprint.State != before {
				return httpapi.Invalid(map[string]string{"state": "A future sprint can become active, and an active one closed. Nothing else is possible."})
			}
			if sprint.State == api.SprintStateActive && (sprint.Start == nil || sprint.End == nil) {
				return httpapi.Invalid(map[string]string{"endDate": "An active sprint needs a start and an end."})
			}
			if starts {
				var active bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM sprints WHERE project_id = $1 AND state = 'active')", sprint.ProjectID).Scan(&active); err != nil {
					return err
				}
				if active {
					return httpapi.Fail(http.StatusBadRequest, "This board already has an active sprint. Complete it first.")
				}
			}
			if ends {
				if err := closeSprint(ctx, tx, u, &sprint, nil); err != nil {
					return err
				}
			}
			out = sprint
			if _, err := tx.Exec(ctx, `UPDATE sprints SET name = $2, goal = $3, state = $4::text::sprint_state, start_at = $5, end_at = $6,
				started_at = CASE WHEN $7 THEN clock_timestamp() ELSE started_at END WHERE id = $1`,
				sprint.ID, sprint.Name, sprint.Goal, string(sprint.State), sprint.Start, sprint.End, starts); err != nil || ends {
				return err // closeSprint told webhooks
			}
			kind := events.SprintUpdated
			if starts {
				kind = events.SprintStarted
			}
			return events.Queue(ctx, tx, events.Event{Kind: kind, Actor: u.AccountID, Sprint: sprint.ID})
		})
		if err != nil {
			return err
		}
		httpapi.JSON(w, http.StatusOK, out.API(s.Auth.Origin(r)))
		return nil
	}
}

// closeSprint keeps the finished issues with the sprint and moves the others to
// another sprint, or to the backlog if to is nil. A sub-task goes with its parent.
// The project must be locked.
func closeSprint(ctx context.Context, tx pgx.Tx, u auth.User, sprint *issues.Sprint, to *issues.Sprint) error {
	if _, err := tx.Exec(ctx, `INSERT INTO sprint_issues (sprint_id, issue_id, finished)
		SELECT i.sprint_id, i.id, st.category = 'done' FROM issues i
			LEFT JOIN issues parent ON parent.id = i.parent_id AND `+issues.Follows("i")+`
			JOIN statuses st ON st.id = coalesce(parent.status_id, i.status_id)
		WHERE i.sprint_id = $1 AND i.project_id IN (SELECT visible_projects($2))`, sprint.ID, u.AccountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE issues i SET sprint_id = NULL FROM sprint_issues m
		WHERE m.issue_id = i.id AND m.sprint_id = $1 AND m.finished AND i.project_id IN (SELECT visible_projects($2))`, sprint.ID, u.AccountID); err != nil {
		return err
	}
	if err := issues.EmptySprint(ctx, tx, u, *sprint, to); err != nil {
		return err
	}
	sprint.State = api.SprintStateClosed
	if err := tx.QueryRow(ctx, "UPDATE sprints SET state = 'closed', completed_at = clock_timestamp() WHERE id = $1 RETURNING completed_at", sprint.ID).Scan(&sprint.Completed); err != nil {
		return err
	}
	return events.Queue(ctx, tx, events.Event{Kind: events.SprintClosed, Actor: u.AccountID, Sprint: sprint.ID})
}

func (s *Service) deleteSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.change(r, u, func(ctx context.Context, tx pgx.Tx, sprint issues.Sprint) error {
		if sprint.State == api.SprintStateClosed {
			// This removes the record of what the team finished.
			if _, err := access.Require(ctx, tx, u.AccountID, sprint.ProjectID, access.AdministerProjects); err != nil {
				return err
			}
		}
		if err := issues.EmptySprint(ctx, tx, u, sprint, nil); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM sprints WHERE id = $1", sprint.ID); err != nil {
			return err
		}
		return events.Queue(ctx, tx, events.Event{Kind: events.SprintDeleted, Actor: u.AccountID, Sprint: sprint.ID, Project: sprint.ProjectID, Body: sprint.API(s.Auth.Origin(r))})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// swapSprint exchanges the places of two future sprints.
func (s *Service) swapSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.SwapSprintJSONBody](w, r)
	if err != nil {
		return err
	}
	if body.SprintToSwapWith == nil {
		return httpapi.Invalid(map[string]string{"sprintToSwapWith": "Choose a sprint."})
	}
	err = s.change(r, u, func(ctx context.Context, tx pgx.Tx, sprint issues.Sprint) error {
		// The lock on the project keeps the other one as it is too.
		other, err := oneSprint(issues.ReadSprints(ctx, tx, u, "AND s.id = $2", *body.SprintToSwapWith))
		if err != nil {
			return err
		}
		if other.ProjectID != sprint.ProjectID || sprint.State != api.SprintStateFuture || other.State != api.SprintStateFuture {
			return httpapi.Invalid(map[string]string{"sprintToSwapWith": "Only future sprints of the same board can swap places."})
		}
		_, err = tx.Exec(ctx, `UPDATE sprints s SET position = coalesce(o.position, o.id) FROM sprints o
			WHERE s.id = ANY($1) AND o.id = ANY($1) AND s.id <> o.id`, []int64{sprint.ID, other.ID})
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) moveToSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	return s.Issues.Move(w, r, u, sprint.ProjectID, issues.Place{Sprint: sprint.ID})
}

func (s *Service) sprintIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	b := board{ProjectID: sprint.ProjectID}
	if q := r.URL.Query(); q.Has("quickFilterId") {
		id, err := strconv.ParseInt(q.Get("boardId"), 10, 64)
		if err != nil {
			return missingBoard
		}
		if _, err = one(read(r.Context(), s.DB, u, "AND b.id=$2 AND p.id=$3", id, b.ProjectID)); err != nil {
			return err
		}
		b.ID = id
	}
	return s.page(w, r, u, b, issues.Place{Sprint: sprint.ID})
}

// countSprint counts the issues of an active or future sprint.
var countSprint = `SELECT count(*) FILTER (WHERE st.category = 'done'), count(*) FILTER (WHERE st.category <> 'done')
	FROM issues i JOIN statuses st ON st.id = i.status_id
	WHERE i.sprint_id = $1 AND NOT ` + issues.Follows("i") + ` AND ` + access.VisibleIssue("i", "$2")

func (s *Service) sprintCounts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	var out api.SprintCounts
	if sprint.State == api.SprintStateClosed {
		counts, err := s.closedCounts(r.Context(), u, sprint.ID)
		if err != nil {
			return err
		}
		out = counts[sprint.ID]
	} else if err := s.DB.QueryRow(r.Context(), countSprint, sprint.ID, u.AccountID).Scan(&out.Finished, &out.Unfinished); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) completeSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.SprintCompletion](w, r)
	if err != nil {
		return err
	}
	err = s.change(r, u, func(ctx context.Context, tx pgx.Tx, sprint issues.Sprint) error {
		if sprint.State != api.SprintStateActive {
			return httpapi.Fail(http.StatusConflict, "This sprint isn't active any more.")
		}
		var to *issues.Sprint
		if body.MoveTo != nil {
			next, err := oneSprint(issues.ReadSprints(ctx, tx, u, "AND s.id = $2 AND s.project_id = $3 AND s.state = 'future'", *body.MoveTo, sprint.ProjectID))
			if errors.Is(err, issues.ErrNoSprint) {
				return httpapi.Invalid(map[string]string{"moveTo": "Choose a future sprint of this board."})
			}
			if err != nil {
				return err
			}
			to = &next
		}
		// The person decided by these numbers.
		var now api.SprintCounts
		if err := tx.QueryRow(ctx, countSprint, sprint.ID, u.AccountID).Scan(&now.Finished, &now.Unfinished); err != nil {
			return err
		}
		if now.Finished != body.Finished || now.Unfinished != body.Unfinished {
			return httpapi.Fail(http.StatusConflict, "The issues in this sprint have changed. Check the numbers and try again.")
		}
		return closeSprint(ctx, tx, u, &sprint, to)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
