package filters

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/search"
)

const maxCounts = 50

// counts says how many issues of a filter or a query have each value of a field. See
// docs/designs/r5-dashboard-pages.md.
func (s service) counts(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.IssueCountsRequest](w, r)
	if err != nil {
		return err
	}
	limit := int32(10)
	if in.MaxValues != nil {
		limit = *in.MaxValues
	}
	if limit < 1 || limit > maxCounts {
		return httpapi.Invalid(map[string]string{"maxValues": "Use a number from 1 to 50."})
	}
	ctx := r.Context()
	query := ""
	if in.Jql != nil {
		query = *in.Jql
	}
	if in.FilterId != nil {
		if in.Jql != nil {
			return httpapi.Invalid(map[string]string{"jql": "Give either a filter or a query."})
		}
		// Not a number is as good as missing.
		id, _ := strconv.ParseInt(*in.FilterId, 10, 64)
		var f api.Filter
		err := s.view(ctx, func(tx pgx.Tx) (err error) {
			f, err = s.readOne(ctx, tx, r, u, id)
			return err
		})
		if err != nil {
			return err
		}
		if f.Jql == nil {
			return badFilter
		}
		query = *f.Jql
	}
	out, err := search.CountValues(ctx, s.DB, u, query, in.Field, limit)
	var known *httpapi.Error
	if in.FilterId != nil && errors.As(err, &known) && known.Status == http.StatusBadRequest && known.Fields["field"] == "" {
		return badFilter
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
