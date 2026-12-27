package devinfo

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

func summary(db *pgxpool.Pool) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		issue, err := issues.Find(r, db, u)
		if err != nil {
			return err
		}
		start, size, err := httpapi.Page(r.URL.Query(), 10, 10)
		if err != nil {
			return err
		}
		rows, err := db.Query(r.Context(), `WITH linked AS (
 SELECT d.*,row_number() OVER (PARTITION BY client,kind,
 CASE kind WHEN 'builds' THEN entity WHEN 'deployments' THEN environment ELSE d.id::text END
 ORDER BY CASE WHEN kind='builds' THEN run END DESC,d.updated DESC,run DESC,d.id DESC) AS latest
 FROM development d JOIN development_links l ON l.item=d.id JOIN issues i ON i.id=l.issue_id
 WHERE i.id=$2 AND `+access.VisibleIssue("i", "$1")+`),
 ranked AS (SELECT *,row_number() OVER (PARTITION BY kind ORDER BY
 (data->>'status'='OPEN') DESC NULLS LAST,updated DESC,id DESC) AS n,
 count(*) OVER (PARTITION BY kind) AS total FROM linked WHERE latest=1)
 SELECT kind,updated,total,n,data->>'url',coalesce(data->>'displayName',data->>'message',data->>'title',data->>'name'),
 coalesce(data->>'state',data->>'status',''),coalesce(data->'author'->>'name',data->'lastCommit'->'author'->>'name',''),
 coalesce(data->'environment'->>'displayName',data->>'pipelineId',data->>'sourceBranch',data->>'displayId','')
 FROM ranked WHERE (kind='commits' AND (n=1 OR n>$3 AND n-$3<=$4)) OR (kind<>'commits' AND n<=10)
 ORDER BY kind,n`, u.AccountID, issue.ID, start, size)
		if err != nil {
			return err
		}
		defer rows.Close()
		out := api.IssueDevelopment{PullRequests: []api.DevelopmentItem{}, Branches: []api.DevelopmentItem{}, Commits: []api.DevelopmentItem{}, Builds: []api.DevelopmentItem{}, Deployments: []api.DevelopmentItem{}}
		for rows.Next() {
			var kind string
			var item api.DevelopmentItem
			var n, total int64
			if err = rows.Scan(&kind, &item.Updated, &total, &n, &item.Url, &item.Title, &item.State, &item.Author, &item.Detail); err != nil {
				return err
			}
			item.Updated = item.Updated.UTC()
			switch kind {
			case "commits":
				out.TotalCommits = int(total)
				if n > start && n-start <= int64(size) {
					out.Commits = append(out.Commits, item)
				}
			case "branches":
				out.Branches = append(out.Branches, item)
			case "pullRequests":
				out.PullRequests = append(out.PullRequests, item)
			case "builds":
				out.Builds = append(out.Builds, item)
			case "deployments":
				out.Deployments = append(out.Deployments, item)
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		httpapi.JSON(w, 200, out)
		return nil
	}
}
