package jira

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/workflows"
)

func (p *importProject) lookup(ctx context.Context, tx pgx.Tx) error {
	key := p.project.Key
	var current string
	err := tx.QueryRow(ctx, `SELECT j.project_id,j.state='done',p.key FROM jira_imports j JOIN projects p ON p.id=j.project_id
 WHERE j.site=$1 AND j.jira_id=$2 AND j.project_id IN (SELECT visible_projects($3)) FOR UPDATE OF p`, p.site, p.project.ID, p.admin).Scan(&p.id, &p.done, &current)
	if err == nil {
		if p.done {
			return nil
		}
		if current != key {
			return changed
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

func (p *importProject) reserve(ctx context.Context, tx pgx.Tx) error {
	if p.id != 0 {
		return nil
	}
	key := p.project.Key
	if err := projects.TakeKey(ctx, tx, p.admin, 0, key); err != nil {
		var conflict *httpapi.Error
		if errors.As(err, &conflict) {
			return taken
		}
		return err
	}
	return nil
}

func (p *importProject) start(ctx context.Context, tx pgx.Tx) error {
	if p.done {
		return nil
	}
	if p.id != 0 {
		return p.workflow(ctx, tx, p.order)
	}
	key := p.project.Key
	name := shorten(strings.TrimSpace(p.project.Name), 80)
	if name == "" {
		return invalid
	}
	if name != p.project.Name {
		p.notes = append(p.notes, "Project name shortened or trimmed.")
	}
	err := tx.QueryRow(ctx, "INSERT INTO projects(key,name,description,lead_account_id) VALUES ($1,$2,$3,$4) RETURNING id", key, name, p.project.Description, p.admin).Scan(&p.id)
	if err != nil {
		return err
	}
	var flow string
	for n := 1; ; n++ {
		err = tx.QueryRow(ctx, `INSERT INTO workflows(name,transitions) VALUES ($1,'[]') ON CONFLICT DO NOTHING RETURNING id::text`, p.name(n)).Scan(&flow)
		if !errors.Is(err, pgx.ErrNoRows) {
			break
		}
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH created AS (UPDATE projects SET workflow_scheme_id=simple_scheme($1::text::uuid) WHERE id=$2 AND id IN (SELECT visible_projects($3)) RETURNING id,permission_scheme_id)
 INSERT INTO jira_imports(site,jira_id,project_id,started_by,workflow_id,workflow_version,permission_scheme_id)
 SELECT $4,$5,id,$3,$1::text::uuid,0,permission_scheme_id FROM created`, flow, p.id, p.admin, p.site, p.project.ID)
	if err != nil {
		return err
	}
	return p.workflow(ctx, tx, p.order)
}

func (p *importProject) name(n int) string {
	name := p.project.Key + ": imported from Jira"
	if n > 1 {
		return fmt.Sprintf("%s %d", name, n)
	}
	return name
}

func (p *importProject) write(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, p.db, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, p.admin, "import"); err != nil {
			return err
		}
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('role deletion'))"); err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, p.admin, p.id, access.Administer); err != nil {
			return changed
		}
		// A scheme replacement or edit between pages could expose earlier issues.
		err := tx.QueryRow(ctx, `SELECT coalesce(j.level_id,0)
 FROM jira_imports j JOIN projects p ON p.id=j.project_id
 JOIN workflows w ON w.id=j.workflow_id AND w.version=j.workflow_version
 LEFT JOIN security_schemes s ON s.id=p.security_scheme_id
 LEFT JOIN security_levels l ON l.scheme_id=s.id AND l.id=j.level_id
 WHERE j.project_id=$1 AND p.id IN (SELECT visible_projects($2)) AND p.key=$3 AND j.state='running'
 AND p.permission_scheme_id=j.permission_scheme_id AND p.workflow_id=j.workflow_id AND NOT EXISTS (SELECT FROM workflow_overrides WHERE scheme_id=p.workflow_scheme_id)
 AND ((j.level_id IS NULL AND s.id IS NULL) OR (l.id IS NOT NULL AND s.version=1)) FOR SHARE OF w`, p.id, p.admin, p.project.Key).Scan(&p.level)
		if err != nil {
			return changed
		}
		return fn(ctx, tx)
	})
	return writeError(ctx, err)
}

func (p *importProject) secure(ctx context.Context, tx pgx.Tx) error {
	if p.level != 0 {
		return nil
	}
	var scheme int64
	for n := 1; ; n++ {
		err := tx.QueryRow(ctx, "INSERT INTO security_schemes(name) VALUES ($1) ON CONFLICT DO NOTHING RETURNING id", p.name(n)).Scan(&scheme)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		break
	}
	err := tx.QueryRow(ctx, `INSERT INTO security_levels(scheme_id,name) VALUES ($1,'Restricted in Jira') RETURNING id`, scheme).Scan(&p.level)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO security_members(level_id,holder,role_id) VALUES ($1,'projectRole',$2)", p.level, access.LeadRole); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH secured AS (UPDATE projects SET security_scheme_id=$1 WHERE id=$2 AND id IN (SELECT visible_projects($3)) RETURNING id)
 UPDATE jira_imports SET level_id=$4 WHERE project_id IN (SELECT id FROM secured)`, scheme, p.id, p.admin, p.level)
	return err
}

func (p *importProject) finish(ctx context.Context, tx pgx.Tx) error {
	if err := p.fileHistory(ctx, tx); err != nil {
		return err
	}
	// An administrator may have cleared a level while the command was stopped.
	if p.level != 0 {
		var exposed bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM issues i JOIN jira_originals o ON o.issue_id=i.id
 WHERE i.project_id=$1 AND i.level_id IS DISTINCT FROM $2 AND o.data #>> '{fields,security}' IS NOT NULL
 AND `+access.VisibleIssue("i", "$3")+")", p.id, p.level, p.admin).Scan(&exposed)
		if err != nil {
			return err
		}
		if exposed {
			return changed
		}
	}
	if err := p.match(ctx, tx, p.people); err != nil {
		return err
	}
	if err := p.saveParents(ctx, tx); err != nil {
		return err
	}
	if err := p.saveLinks(ctx, tx); err != nil {
		return err
	}
	if err := p.saveSprints(ctx, tx); err != nil {
		return err
	}
	lead := p.accounts[p.project.Lead.AccountID]
	var active bool
	err := tx.QueryRow(ctx, "SELECT active FROM users WHERE account_id=$1 FOR SHARE", lead).Scan(&active)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !active {
		lead = p.admin
		p.notes = append(p.notes, "The importing administrator leads this project.")
	}
	ids := []string{lead}
	for id := range p.members {
		if account := p.accounts[id]; account != "" {
			ids = append(ids, account)
		}
	}
	tag, err := tx.Exec(ctx, `INSERT INTO project_members(project_id,account_id,role_id)
 SELECT DISTINCT $1::bigint,id,CASE WHEN id=$2 THEN $3::bigint ELSE default_role() END
 FROM unnest($4::text[]) id WHERE $1 IN (SELECT visible_projects($5))
 ON CONFLICT (project_id,account_id) DO UPDATE SET role_id=excluded.role_id`, p.id, lead, access.LeadRole, ids, p.admin)
	if err != nil {
		return err
	}
	var made, total int
	err = tx.QueryRow(ctx, `WITH published AS (UPDATE projects SET lead_account_id=$1
 WHERE id=$2 AND id IN (SELECT visible_projects($3)) RETURNING id)
 UPDATE jira_imports j SET state='done',finished_at=now() WHERE project_id IN (SELECT id FROM published)
 RETURNING accounts_created,(SELECT count(*) FROM jira_ids m WHERE m.project_id=j.project_id AND kind='issue')`, lead, p.id, p.admin).Scan(&made, &total)
	if err != nil {
		return err
	}
	p.notes = append(p.notes, note{"summary", []string{fmt.Sprint(total), fmt.Sprint(tag.RowsAffected()), fmt.Sprint(made)}})
	return nil
}
