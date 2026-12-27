package boards

import (
	"net/http"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/versions"
)

// versions lists those of the board's project. The published answer has no schema, so
// it has the shape of the other lists of a board.
func (s *Service) versions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	released, err := httpapi.Bool(q, "released")
	if err != nil {
		return err
	}
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	found, err := versions.Read(r.Context(), s.DB, u.AccountID, "v.project_id = $2 AND (NOT $3 OR v.released = $4)", b.ProjectID, q.Get("released") != "", released)
	if err != nil {
		return err
	}
	shown := httpapi.Slice(found, startAt, maxResults)
	values := make([]api.Version, len(shown))
	for n, v := range shown {
		values[n] = v.API(s.Auth.Origin(r))
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"values": values, "startAt": startAt, "maxResults": maxResults, "total": len(found), "isLast": startAt+int64(len(shown)) >= int64(len(found)),
	})
	return nil
}
