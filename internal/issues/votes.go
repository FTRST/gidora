package issues

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) VoteRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/votes"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.votes))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.changeVote))
	mux.HandleFunc("DELETE "+path, s.Auth.Require(s.changeVote))
}

func (i issue) voteSummary(origin string, viewer auth.User) api.Votes {
	return api.Votes{
		Self:     new(selfLink(origin, i.id) + "/votes"),
		Votes:    new(int64(len(i.voters))),
		HasVoted: new(slices.Contains(i.voters, viewer.AccountID)),
	}
}

func (s *Service) votes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out api.Votes
	ctx := r.Context()
	// Read names and access from the same snapshot.
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		i, err := find(r, tx, u)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+auth.Columns+` FROM users u
			WHERE u.account_id = ANY($1) AND u.account_id IN (SELECT visible_users($2))
			ORDER BY u.display_name COLLATE "C", u.account_id`, i.voters, u.AccountID)
		if err != nil {
			return err
		}
		users, err := pgx.CollectRows(rows, auth.ScanUser)
		if err != nil {
			return err
		}
		origin := s.Auth.Origin(r)
		out = i.voteSummary(origin, u)
		people := make([]api.User, 0, len(users))
		for _, person := range users {
			people = append(people, person.API(origin, u))
		}
		out.Voters = &people
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) changeVote(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		i, _, err := writable(r, tx, u, access.BrowseProjects)
		if err != nil {
			return err
		}
		if r.Method == http.MethodDelete {
			if i.resolution.ID != 0 {
				return httpapi.Fail(404, "The vote was not found.")
			}
			tag, err := tx.Exec(ctx, `DELETE FROM issue_votes v USING issues i
				WHERE i.id = $1 AND v.issue_id = i.id AND v.account_id = $2 AND `+access.VisibleIssue("i", "$2"), i.id, u.AccountID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return httpapi.Fail(404, "The vote was not found.")
			}
			return nil
		}
		if i.resolution.ID != 0 || slices.Contains(i.voters, u.AccountID) {
			return httpapi.Fail(400, "You cannot vote on this issue.")
		}
		tag, err := tx.Exec(ctx, `INSERT INTO issue_votes (issue_id, account_id)
			SELECT i.id, $2 FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
			AND (SELECT count(*) FROM issue_votes v WHERE v.issue_id = i.id) < 50000`, i.id, u.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpapi.Fail(413, "This issue has reached the vote limit.")
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
