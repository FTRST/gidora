package issues

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/worktime"
)

type workInput struct {
	seconds    int64
	started    time.Time
	body       json.RawMessage
	visibility *Visibility
}

func readWorkInput(w http.ResponseWriter, r *http.Request) (in workInput, err error) {
	if r.Method == "DELETE" {
		return in, nil
	}
	fields, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return in, err
	}
	wrong := map[string]string{}
	for k, raw := range fields {
		switch k {
		case "timeSpent":
			var text string
			json.Unmarshal(raw, &text)
			n, ok := worktime.Parse(text)
			if !ok || n <= 0 || fields["timeSpentSeconds"] != nil {
				wrong[k] = "Send one positive duration."
			}
			in.seconds = n
		case "timeSpentSeconds":
			if json.Unmarshal(raw, &in.seconds) != nil || in.seconds <= 0 || in.seconds > worktime.Max {
				wrong[k] = "Send a positive number of seconds."
			}
		case "started":
			var value string
			json.Unmarshal(raw, &value)
			start, ok := ParseMoment(value)
			if !ok {
				wrong[k] = "Send a date and time with an offset."
			}
			in.started = start
		case "visibility":
			v, message := readVisibility(raw)
			if message != "" {
				wrong[k] = message
			}
			in.visibility = v
		case "comment":
			in.body = raw
			if !isNull(raw) {
				_, bad := ReadComment(map[string]json.RawMessage{"body": raw})
				if len(bad) > 0 {
					wrong[k] = "Enter a valid comment."
				}
			}
		default:
			wrong[k] = "This field cannot be set."
		}
	}
	if r.Method == "POST" && in.seconds == 0 {
		wrong["timeSpent"] = "Enter the time spent."
	}
	if len(fields) == 0 {
		return in, httpapi.Fail(400, "Send a worklog.")
	}
	if len(wrong) > 0 {
		return in, httpapi.Invalid(wrong)
	}
	return in, nil
}

func adjusted(r *http.Request, left *int64, delta int64) (*int64, error) {
	q := r.URL.Query()
	bad := httpapi.Fail(400, "Check the estimate adjustment and duration.")
	switch q.Get("adjustEstimate") {
	case "leave":
		return left, nil
	case "new":
		n, ok := worktime.Parse(q.Get("newEstimate"))
		if !ok {
			return nil, bad
		}
		return &n, nil
	case "manual":
		key := "reduceBy"
		if r.Method == "DELETE" {
			key = "increaseBy"
		}
		n, ok := worktime.Parse(q.Get(key))
		if !ok || r.Method == "PUT" {
			return nil, bad
		}
		delta = n
		if r.Method == "DELETE" {
			delta = -n
		}
	case "", "auto":
	default:
		return nil, bad
	}
	if left == nil {
		return nil, nil
	}
	n := max(0, *left-delta)
	if n > worktime.Max {
		return nil, bad
	}
	return &n, nil
}

func visibilityOf(l api.Worklog) Visibility {
	if l.Visibility == nil {
		return Visibility{}
	}
	return Visibility{Type: string(*l.Visibility.Type), Value: deref(l.Visibility.Value), Identifier: l.Visibility.Identifier}
}

func (s *Service) changeWork(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, origin := r.Context(), s.Auth.Origin(r)
	adding, deleting := r.Method == "POST", r.Method == "DELETE"
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var seen Visibility
	if !adding {
		i, err := find(r, s.DB, u)
		if err != nil {
			return err
		}
		l, err := ReadWorklog(ctx, s.DB, origin, u, i.id, id)
		if err != nil {
			return err
		}
		seen = visibilityOf(l)
	}
	in, err := readWorkInput(w, r)
	if err != nil {
		return err
	}
	var result api.Worklog
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		i, grants, err := writable(r, tx, u, access.BrowseProjects, append(seen.Groups(), in.visibility.Groups()...)...)
		if err != nil {
			return err
		}
		var old int64
		var previous json.RawMessage
		kind := events.WorklogCreated
		if adding {
			if !grants.Can(access.WorkOnIssues) {
				return access.Forbidden
			}
			if in.started.IsZero() {
				in.started = time.Now()
			}
		} else {
			l, err := ReadWorklog(ctx, tx, origin, u, i.id, id)
			if err != nil {
				return err
			}
			current := visibilityOf(l)
			if !SameVisibility(current, seen) {
				return httpapi.Fail(409, "Reload the worklog.")
			}
			own, all := access.EditOwnWorklogs, access.EditAllWorklogs
			kind = events.WorklogUpdated
			if deleting {
				own, all = access.DeleteOwnWorklogs, access.DeleteAllWorklogs
				kind = events.WorklogDeleted
			}
			if !grants.Can(all) && (*l.Author.AccountId != u.AccountID || !grants.Can(own)) {
				return access.Forbidden
			}
			old = *l.TimeSpentSeconds
			previous, _ = l.Comment.(json.RawMessage)
			if !deleting {
				if in.seconds == 0 {
					in.seconds = old
				}
				if in.started.IsZero() {
					in.started = *l.Started
				}
				if in.body == nil {
					in.body = previous
				}
			} else {
				in.started = *l.Started
			}
		}
		if isNull(in.body) {
			in.body = nil
		}
		if in.body != nil {
			if err := CheckPictures(ctx, tx, u, i.id, "comment", in.body, previous); err != nil {
				return err
			}
		}
		replace := in.visibility != nil && !SameVisibility(*in.visibility, seen)
		var limits Limits
		if replace {
			limits, err = in.visibility.Limits(ctx, tx, u, i.projectID, "visibility")
			if err != nil {
				return err
			}
		}
		left, err := adjusted(r, i.remaining, in.seconds-old)
		if err != nil {
			return err
		}
		// Take the sync lock last, just before stamping the row.
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(712408)"); err != nil {
			return err
		}
		if adding {
			err = tx.QueryRow(ctx, `INSERT INTO worklogs (issue_id, author_account_id, editor, started, seconds, body, visibility, role_id, group_id)
				SELECT i.id, $2, $2, $3, $4, $5, $6, $7, $8::text::uuid FROM issues i
				WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+" RETURNING id",
				i.id, u.AccountID, in.started, in.seconds, in.body, limits.kind, limits.role, limits.group).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `UPDATE worklogs w SET editor = $2, started = $3, seconds = $4, body = $5, updated_at = clock_timestamp(), deleted = $6,
				visibility = CASE WHEN $7 THEN $8 ELSE w.visibility END, role_id = CASE WHEN $7 THEN $9 ELSE w.role_id END,
				group_id = CASE WHEN $7 THEN $10::text::uuid ELSE w.group_id END
				FROM issues i WHERE i.id = $1 AND w.issue_id = i.id AND w.id = $11 AND NOT w.deleted
				AND `+access.VisibleIssue("i", "$2")+" AND "+access.VisibleComment("w", "i", "$2")+" RETURNING w.id",
				i.id, u.AccountID, in.started, in.seconds, in.body, deleting, replace, limits.kind, limits.role, limits.group, id).Scan(&id)
		}
		if err != nil {
			return err
		}
		public := seen.Everyone() && (in.visibility == nil || in.visibility.Everyone())
		if _, err = tx.Exec(ctx, `UPDATE issues i SET remaining_estimate = $3, updated_at = CASE WHEN $4 THEN clock_timestamp() ELSE updated_at END
			WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2"), i.id, u.AccountID, left, public); err != nil {
			return err
		}
		if public {
			var changes []Change
			if old != in.seconds {
				changes = append(changes, Change{Field: "timeSpent", FromText: worktime.Format(old), ToText: worktime.Format(in.seconds)})
			}
			if from, to := deref(formatted(i.remaining)), deref(formatted(left)); from != to {
				changes = append(changes, Change{Field: "remainingEstimate", FromText: from, ToText: to})
			}
			if _, err = RecordAll(ctx, tx, []int64{i.id}, u, changes...); err != nil {
				return err
			}
		}
		if adding {
			err = notifications.Send(ctx, tx, u.AccountID, i.id, notifications.Event{WorklogID: id})
		} else {
			err = notifications.ForgetWork(ctx, tx, u.AccountID, id)
		}
		if err != nil {
			return err
		}
		if !deleting {
			result, err = ReadWorklog(ctx, tx, origin, u, i.id, id)
			if err != nil {
				return err
			}
		}
		return events.Queue(ctx, tx, events.Event{Kind: kind, Actor: u.AccountID, Issue: i.id, Worklog: id})
	})
	if err != nil {
		return err
	}
	if deleting {
		w.WriteHeader(204)
	} else if adding {
		httpapi.JSON(w, 201, result)
	} else {
		httpapi.JSON(w, 200, result)
	}
	return nil
}
