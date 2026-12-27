package filters

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/reports"
	"github.com/occupysaas/gidora/internal/search"
)

// It doesn't say why, because the filter can name something that they may not know about.
var badFilter = httpapi.Invalid(map[string]string{"filter": "The filter names something that was deleted or that you can't see."})

// progress says how many of the issues that a filter finds now were created and finished on
// each day. See docs/designs/r3-progress-reports.md.
func (s service) progress(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := filterID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var f api.Filter
	err = s.view(ctx, func(tx pgx.Tx) (err error) {
		f, err = s.readOne(ctx, tx, r, u, id)
		return err
	})
	if err != nil {
		return err
	}
	now, err := reports.Now(ctx, s.DB)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	days, moments, err := reports.Period(q.Get("from"), q.Get("to"), q.Get("timeZone"), now)
	if err != nil {
		return err
	}
	if f.Jql == nil {
		return badFilter
	}
	out := api.FilterProgress{Name: f.Name, Days: make([]api.FilterProgressDay, len(days))}
	for n, day := range days {
		out.Days[n].Day = day
	}
	err = reports.ReadFilter(ctx, s.DB, u, *f.Jql, moments, func(_ int64, states []reports.State) error {
		for n := range days {
			before, after := states[n], states[n+1]
			if after.Exists && !before.Exists {
				out.Days[n].Created++
			}
			if after.Status.Category == metadata.Finished && before.Status.Category != metadata.Finished {
				out.Days[n].Finished++
				out.Guessed = out.Guessed || after.Unsure.Status || before.Unsure.Status
			}
		}
		return nil
	})
	if errors.Is(err, search.BadFilter) {
		return badFilter
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
