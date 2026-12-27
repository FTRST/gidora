package search

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
)

func (s *service) sanitize(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.JqlQueriesToSanitize](w, r)
	if err != nil {
		return err
	}
	if len(in.Queries) == 0 || len(in.Queries) > 20 {
		return httpapi.Fail(400, "Send 1 to 20 queries.")
	}
	seen := map[[2]string]bool{}
	for _, item := range in.Queries {
		key := [2]string{value(item.AccountId), item.Query}
		if seen[key] || utf8.RuneCountInString(key[0]) > 128 || strings.TrimSpace(item.Query) == "" {
			return httpapi.Fail(400, "Send distinct queries and valid account IDs.")
		}
		seen[key] = true
		if item.AccountId != nil && *item.AccountId != u.AccountID && !u.Administrator {
			return httpapi.Fail(403, "Only server administrators can choose another account.")
		}
		if strings.ContainsRune(value(item.AccountId)+item.Query, 0) {
			return httpapi.Fail(400, "Invalid query.")
		}
	}
	ctx := r.Context()
	out := make([]api.SanitizedJqlQuery, len(in.Queries))
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		byRecipient := map[string][]int{}
		for n, item := range in.Queries {
			id := value(item.AccountId)
			byRecipient[id] = append(byRecipient[id], n)
		}
		for id, indexes := range byRecipient {
			texts := make([]string, len(indexes))
			for i, n := range indexes {
				texts[i] = in.Queries[n].Query
			}
			queries, together := parseTogether(catalog, texts)
			own, err := resolve(ctx, tx, u.AccountID, together)
			if err != nil {
				return err
			}
			var target references
			if id == u.AccountID {
				target = own
			} else if id != "" {
				target, err = resolve(ctx, tx, id, together)
				if err != nil {
					return err
				}
			}
			for i, q := range queries {
				n := indexes[i]
				item := in.Queries[n]
				result := &out[n]
				result.AccountId = item.AccountId
				result.InitialQuery = &item.Query
				result.Errors = &api.ErrorCollection{ErrorMessages: &[]string{"The query contains an invalid or ambiguous reference."}}
				if q == nil {
					continue
				}
				b := builder{viewer: u.AccountID, refs: own, now: time.Now().UTC()}
				if _, err := b.expression(q.Where, false); err != nil {
					var known *httpapi.Error
					if !errors.As(err, &known) {
						return err
					}
					continue
				}
				if sanitizeExpr(q.Where, own, target) {
					result.Errors = nil
					result.SanitizedQuery = new(q.String())
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.SanitizedJqlQueries{Queries: &out})
	return nil
}

// Only substitute IDs resolved as the caller. A name shared by several
// projects cannot safely be replaced with one arbitrarily chosen ID.
func sanitizeExpr(e *jql.Expr, own, target references) bool {
	if e == nil {
		return true
	}
	if !sanitizeExpr(e.Left, own, target) || !sanitizeExpr(e.Right, own, target) {
		return false
	}
	for n := range e.Values {
		v := &e.Values[n]
		if n > 0 && e.Values[0].Kind == jql.LinkedIssues {
			// A link direction has no ID that can take its place.
			if len(target.linkTypes) == 0 {
				return false
			}
			continue
		}
		if v.Kind == jql.Empty || v.Kind == jql.CurrentUser || v.Kind == jql.Sprints {
			continue
		}
		text := &v.Text
		field := e.Field
		if v.Kind == jql.Versions {
			if v.Project == "" {
				continue
			}
			text, field = &v.Project, "project"
		}
		id, other := own.forField(field), target.forField(field)
		if v.Kind == jql.MembersOf {
			id, other = own.groups, target.groups
		}
		if id != nil {
			if id[*text] == "" {
				return false
			}
			if id[*text] != other[*text] {
				*text = id[*text]
			}
			continue
		}
		ids := func(ref references) []int64 {
			switch field {
			case "level":
				return ref.levels[*text]
			case "sprint":
				return ref.sprints[*text]
			case "component":
				return ref.components[*text]
			case "fixVersion", "affectedVersion":
				return ref.versions[*text]
			case "type":
				t, ok := metadata.FindType(ref.types, *text, "")
				if !ok {
					t, ok = metadata.FindType(ref.types, "", *text)
				}
				if ok {
					return []int64{int64(t.ID)}
				}
			case "priority":
				p, ok := metadata.FindPriority(ref.priorities, *text, "")
				if !ok {
					p, ok = metadata.FindPriority(ref.priorities, "", *text)
				}
				if ok {
					return []int64{int64(p.ID)}
				}
			default:
				if f := own.custom[field]; f.Choices() {
					return ref.options[choice{f.ID, *text}]
				}
				return []int64{}
			}
			return nil
		}
		before, after := ids(own), ids(target)
		if before == nil {
			return false
		}
		if !slices.Equal(before, after) {
			if len(before) != 1 {
				return false
			}
			*text = strconv.FormatInt(before[0], 10)
		}
	}
	return true
}
