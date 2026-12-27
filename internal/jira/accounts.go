package jira

import (
	"context"
	"maps"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

var unsafeID = regexp.MustCompile("[^A-Za-z0-9_-]")

func (p *importProject) match(ctx context.Context, tx pgx.Tx, people people) error {
	var ids []string
	for id, person := range people {
		p.known.add(person)
		if p.accounts[id] == "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	rows, err := tx.Query(ctx, "SELECT jira_id,local_id FROM jira_ids WHERE site=$1 AND kind='person' AND jira_id=ANY($2)", p.site, ids)
	if err != nil {
		return err
	}
	var remote, local string
	_, err = pgx.ForEachRow(rows, []any{&remote, &local}, func() error { p.accounts[remote] = local; return nil })
	if err != nil {
		return err
	}
	// Real addresses may match an account. Generated ones must always be new.
	var emails, names, real []string
	missing := map[string]string{}
	for _, id := range ids {
		if p.accounts[id] != "" {
			continue
		}
		person := p.known[id]
		name := strings.TrimSpace(person.DisplayName)
		if name == "" {
			name = id
		}
		email := strings.TrimSpace(person.EmailAddress)
		if email == "" {
			missing[id] = name
			continue
		}
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			return badAddress
		}
		real = append(real, id)
		emails = append(emails, email)
		names = append(names, name)
	}
	made := 0
	if len(real) > 0 {
		tag, err := tx.Exec(ctx, `INSERT INTO users(email,display_name,password_hash,active)
 SELECT email,name,'',false FROM unnest($1::text[],$2::text[]) AS a(email,name) ON CONFLICT DO NOTHING`, emails, names)
		if err != nil {
			return err
		}
		made = int(tag.RowsAffected())
		rows, err := tx.Query(ctx, `SELECT a.id,u.account_id FROM unnest($1::text[],$2::text[]) AS a(id,email)
 JOIN users u ON email_matches(u.email, a.email) WHERE u.account_id IN (SELECT visible_users($3)) FOR SHARE OF u`, real, emails, p.admin)
		if err != nil {
			return err
		}
		_, err = pgx.ForEachRow(rows, []any{&remote, &local}, func() error { p.accounts[remote] = local; return nil })
		if err != nil {
			return err
		}
	}
	for n := 1; len(missing) > 0; n++ {
		var b pgx.Batch
		suffix := ""
		if n > 1 {
			suffix = "-" + strconv.Itoa(n)
		}
		for _, id := range slices.Sorted(maps.Keys(missing)) {
			email := shorten(unsafeID.ReplaceAllString(id, "-"), 64-len(suffix)) + suffix + "@jira.invalid"
			b.Queue(`INSERT INTO users(email,display_name,password_hash,active) VALUES ($1,$2,'',false)
 ON CONFLICT DO NOTHING RETURNING account_id`, email, missing[id]).Query(func(rows pgx.Rows) error {
				if rows.Next() {
					var account string
					if err := rows.Scan(&account); err != nil {
						return err
					}
					p.accounts[id] = account
					delete(missing, id)
					made++
				}
				return rows.Err()
			})
		}
		if err := tx.SendBatch(ctx, &b).Close(); err != nil {
			return err
		}
	}
	accounts := make([]string, len(ids))
	for i, id := range ids {
		accounts[i] = p.accounts[id]
		if accounts[i] == "" {
			return changed
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO jira_ids(site,kind,jira_id,local_id)
 SELECT $1,'person',id,account FROM unnest($2::text[],$3::text[]) AS a(id,account) ON CONFLICT DO NOTHING`, p.site, ids, accounts)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE jira_imports SET accounts_created=accounts_created+$1 WHERE project_id=$2 AND project_id IN (SELECT visible_projects($3))", made, p.id, p.admin)
	return err
}
