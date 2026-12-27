package boards

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/search"
)

const maxQuick = 20

var missingQuick = httpapi.Fail(404, "The quick filter was not found.")

const quickBoard = `board_id=$2 AND board_id IN (SELECT id FROM boards WHERE project_id IN (SELECT visible_projects($1)))`

func quick(ctx context.Context, db metadata.Querier, u auth.User, id int64) ([]api.BoardQuickFilter, error) {
	rows, err := db.Query(ctx, "SELECT board_id,description,id,jql,name,position FROM board_quick_filters WHERE "+quickBoard+" ORDER BY position", u.AccountID, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[api.BoardQuickFilter])
}

func quickIndex(all []api.BoardQuickFilter, id string) int {
	return slices.IndexFunc(all, func(f api.BoardQuickFilter) bool { return strconv.FormatInt(f.Id, 10) == id })
}

func (s *Service) quickFilters(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	all, err := quick(ctx, s.DB, u, b.ID)
	if err != nil {
		return err
	}
	if len(all) > 0 {
		queries := make([]string, len(all))
		for i, f := range all {
			queries[i] = *f.Jql
		}
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			readable, err := search.Readable(ctx, tx, u, queries)
			if err != nil {
				return err
			}
			for i, ok := range readable {
				if !ok {
					all[i].Jql = nil
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if id := r.PathValue("quickFilterId"); id != "" {
		i := quickIndex(all, id)
		if i < 0 {
			return missingQuick
		}
		httpapi.JSON(w, 200, all[i])
		return nil
	}
	return writePage(w, r, all)
}

func (s *Service) changeQuick(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in api.QuickFilterChange
	var err error
	if r.Method != "DELETE" {
		in, err = httpapi.Read[api.QuickFilterChange](w, r)
		if err != nil {
			return err
		}
	}
	var f api.BoardQuickFilter
	err = s.changeBoard(r, u, func(ctx context.Context, tx pgx.Tx, b board) error {
		all, err := quick(ctx, tx, u, b.ID)
		if err != nil {
			return err
		}
		create := r.Method == "POST"
		if create {
			if len(all) >= maxQuick {
				return httpapi.Invalid(map[string]string{"board": "A board can have at most 20 quick filters."})
			}
			f = api.BoardQuickFilter{BoardId: b.ID, Position: len(all)}
		} else {
			i := quickIndex(all, r.PathValue("quickFilterId"))
			if i < 0 {
				return missingQuick
			}
			f = all[i]
		}
		if r.Method == "DELETE" {
			if _, err := tx.Exec(ctx, "DELETE FROM board_quick_filters WHERE "+quickBoard+" AND id=$3", u.AccountID, b.ID, f.Id); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "UPDATE board_quick_filters SET position=position-1 WHERE "+quickBoard+" AND position>$3", u.AccountID, b.ID, f.Position)
			return err
		}
		if in.Position != nil {
			if create || *in.Position < 0 || *in.Position >= len(all) || in.Name != nil || in.Jql != nil || in.Description != nil {
				return httpapi.Invalid(map[string]string{"position": "Send just a position in the list, starting at zero."})
			}
			_, err := tx.Exec(ctx, `UPDATE board_quick_filters SET position=CASE WHEN id=$3 THEN $5::integer
				WHEN $4::integer < $5 THEN position-1 ELSE position+1 END WHERE `+quickBoard+`
				AND position BETWEEN least($4::integer,$5::integer) AND greatest($4::integer,$5::integer)`, u.AccountID, b.ID, f.Id, f.Position, *in.Position)
			f.Position = *in.Position
			// Moving doesn't check or disclose a query that this administrator might not see.
			f.Jql = nil
			return err
		}
		if err := checkQuick(ctx, tx, u, in, &f); err != nil {
			return err
		}
		if create {
			return tx.QueryRow(ctx, `INSERT INTO board_quick_filters(board_id,name,description,jql,position)
				SELECT id,$3,$4,$5,$6 FROM boards WHERE id=$2 AND project_id IN (SELECT visible_projects($1)) RETURNING id`,
				u.AccountID, b.ID, f.Name, f.Description, f.Jql, f.Position).Scan(&f.Id)
		}
		_, err = tx.Exec(ctx, "UPDATE board_quick_filters SET name=$3,description=$4,jql=$5 WHERE "+quickBoard+" AND id=$6", u.AccountID, b.ID, f.Name, f.Description, f.Jql, f.Id)
		return err
	})
	if err != nil {
		return err
	}
	switch r.Method {
	case "DELETE":
		w.WriteHeader(204)
	case "POST":
		httpapi.JSON(w, 201, f)
	default:
		httpapi.JSON(w, 200, f)
	}
	return nil
}

func checkQuick(ctx context.Context, tx pgx.Tx, u auth.User, in api.QuickFilterChange, f *api.BoardQuickFilter) error {
	problems := map[string]string{}
	if in.Name == nil {
		problems["name"] = "Give the filter a name."
	} else {
		name, why := checkName(*in.Name)
		if why != "" {
			problems["name"] = "Use 1 to 254 characters on one line."
		}
		f.Name = name
	}
	if in.Description != nil {
		f.Description = strings.TrimSpace(*in.Description)
	}
	if strings.ContainsRune(f.Description, 0) || utf8.RuneCountInString(f.Description) > 1000 {
		problems["description"] = "Use at most 1,000 characters without a zero character."
	}
	if in.Jql == nil || strings.TrimSpace(*in.Jql) == "" || strings.ContainsRune(*in.Jql, 0) {
		problems["jql"] = "Enter a query without a zero character."
	} else {
		query, why, err := checkQuery(ctx, tx, u, *in.Jql)
		if err != nil {
			return err
		}
		if why != "" {
			problems["jql"] = why
		}
		f.Jql = &query
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	return nil
}

func (s *Service) filteredPage(r *http.Request, u auth.User, b board, fn func(metadata.Querier, *search.Filter) error) error {
	q := r.URL.Query()
	ids := q["quickFilterId"]
	if len(ids) == 0 && !q.Has("jql") {
		return s.filtered(r.Context(), u, b, fn)
	}
	queries := []string{b.Query}
	if text := q.Get("jql"); text != "" {
		if strings.ContainsRune(text, 0) {
			return search.BadFilter
		}
		queries = append(queries, text)
	}
	if len(ids) > 0 {
		if len(ids) > maxQuick {
			return search.BadFilter
		}
		all, err := quick(r.Context(), s.DB, u, b.ID)
		if err != nil {
			return err
		}
		for i, id := range ids {
			at := quickIndex(all, id)
			if at < 0 || slices.Contains(ids[:i], id) {
				return search.BadFilter
			}
			queries = append(queries, *all[at].Jql)
		}
	}
	return search.Filtered(r.Context(), s.DB, u, queries, fn)
}
