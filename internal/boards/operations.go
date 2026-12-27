package boards

import (
	"net/http"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/search"
)

func (s *Service) OperationRoutes(mux *http.ServeMux) {
	const boardPath = path + "/{boardId}"
	const software = "/rest/software/1.0/board/{boardId}"
	const own = "/rest/gidora/1/board/{boardId}/quickfilter"
	// /filter/{filterId} overlaps /{boardId}/configuration and the other literal suffixes.
	mux.HandleFunc("GET "+path+"/{part}/{filterId}", s.Auth.Require(s.byFilter))
	mux.HandleFunc("GET "+boardPath+"/project", s.Auth.Require(s.boardProjects))
	mux.HandleFunc("GET "+boardPath+"/project/full", s.Auth.Require(s.fullProjects))
	mux.HandleFunc("GET "+boardPath+"/reports", s.Auth.Require(s.reports))
	mux.HandleFunc("GET "+boardPath+"/features", s.Auth.Require(s.features))
	mux.HandleFunc("PUT "+boardPath+"/features", s.Auth.Require(s.features))
	mux.HandleFunc("GET "+boardPath+"/quickfilter", s.Auth.Require(s.quickFilters))
	mux.HandleFunc("GET "+boardPath+"/quickfilter/{quickFilterId}", s.Auth.Require(s.quickFilters))
	mux.HandleFunc("POST "+own, s.Auth.Require(s.changeQuick))
	mux.HandleFunc("PUT "+own+"/{quickFilterId}", s.Auth.Require(s.changeQuick))
	mux.HandleFunc("DELETE "+own+"/{quickFilterId}", s.Auth.Require(s.changeQuick))
	mux.HandleFunc("GET "+software+"/issue/approximate-count", s.Auth.Require(s.count(false)))
	mux.HandleFunc("GET "+software+"/backlog/approximate-count", s.Auth.Require(s.count(true)))
	mux.HandleFunc("GET "+software+"/sprint/{sprintId}/issue", s.Auth.Require(s.boardSprint))
	mux.HandleFunc("POST /rest/agile/1.0/backlog/issue", s.Auth.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		return s.Issues.Move(w, r, u, 0, issues.Place{Backlog: true})
	}))
}

func writePage[T any](w http.ResponseWriter, r *http.Request, all []T) error {
	start, size, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	values := httpapi.Slice(all, start, size)
	httpapi.JSON(w, 200, map[string]any{"values": values, "startAt": start, "maxResults": size, "total": len(all), "isLast": start+int64(len(values)) >= int64(len(all))})
	return nil
}

const bySource = `b.id IN (SELECT board_id FROM board_sources WHERE filter_id=$2 AND filter_id IN (SELECT visible_filters($1)))`

func (s *Service) byFilter(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if r.PathValue("part") != "filter" {
		return missingBoard
	}
	return s.all(w, r, u)
}

func (s *Service) boardProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	return writePage(w, r, []api.Project{projects.Link(s.Auth.Origin(r), b.ProjectID, b.Key, b.Project)})
}

func (s *Service) fullProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	p, err := projects.Read(r.Context(), s.DB, u, b.ProjectID)
	if err != nil {
		return err
	}
	if p == nil {
		return missingBoard
	}
	return writePage(w, r, []api.Project{p.API(s.Auth.Origin(r), u)})
}

func (s *Service) reports(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	base := s.Auth.Origin(r) + "/projects/" + b.Key
	reports := []map[string]string{{"key": "status-history", "url": base + "/reports"}}
	if b.Type == "scrum" {
		reports = append(reports, map[string]string{"key": "velocity", "url": base + "/reports"}, map[string]string{"key": "sprint", "url": base + "/sprints"})
	}
	httpapi.JSON(w, 200, map[string]any{"reports": reports})
	return nil
}

func (s *Service) features(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	if r.Method == "PUT" {
		return httpapi.Invalid(map[string]string{"feature": "Board features have no independent switches."})
	}
	field, err := s.estimateField(r.Context(), u, b.ProjectID)
	if err != nil {
		return err
	}
	features := []map[string]any{}
	for _, key := range []string{"BOARD", "BACKLOG", "SPRINTS", "REPORTS", "ESTIMATION", "RELEASES"} {
		state, kind := "ENABLED", "BASIC"
		if key == "ESTIMATION" {
			kind = "ESTIMATION"
		}
		if key == "SPRINTS" && b.Type != "scrum" || key == "ESTIMATION" && field == nil {
			state = "DISABLED"
		}
		features = append(features, map[string]any{"boardId": b.ID, "boardFeature": key, "featureId": key, "featureType": kind, "state": state, "toggleLocked": true})
	}
	httpapi.JSON(w, 200, map[string]any{"features": features})
	return nil
}

func (s *Service) count(backlog bool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		b, err := s.find(r, u)
		if err != nil {
			return err
		}
		if backlog {
			b.Query = ""
		}
		var n int64
		err = s.filteredPage(r, u, b, func(db metadata.Querier, f *search.Filter) error {
			var err error
			n, err = issues.ProjectCount(r.Context(), db, u, b.ProjectID, issues.Place{Backlog: backlog, Filter: f.After})
			return err
		})
		if err != nil {
			return err
		}
		httpapi.JSON(w, 200, api.IssueCountBean{Count: &n})
		return nil
	}
}

func (s *Service) boardSprint(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	if sprint.ProjectID != b.ProjectID {
		return issues.ErrNoSprint
	}
	return s.page(w, r, u, b, issues.Place{Sprint: sprint.ID})
}
