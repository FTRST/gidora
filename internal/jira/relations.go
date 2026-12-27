package jira

import (
	"cmp"
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/metadata"
)

// saveParents runs when all issues are here, because a parent can have a higher
// number than its child.
func (p *importProject) saveParents(ctx context.Context, tx pgx.Tx) error {
	// Types can't change until this ends, and p.standard needs the present ones.
	if err := metadata.LockTypes(ctx, tx, false); err != nil {
		return err
	}
	if err := p.readTypes(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT i.id,i.number,t.level,coalesce(o.data#>>'{fields,issuetype,name}',''),
 o.data#>>'{fields,parent,id}' IS NOT NULL,coalesce(parent.id,0),coalesce(above.level,0)
 FROM issues i JOIN jira_originals o ON o.issue_id=i.id JOIN issue_types t ON t.id=i.type_id
 LEFT JOIN jira_ids m ON m.site=$3 AND m.kind='issue' AND m.jira_id=o.data#>>'{fields,parent,id}' AND m.project_id=$1
 LEFT JOIN issues parent ON parent.id=m.local_id::bigint AND parent.project_id=$1 AND parent.id<>i.id AND `+access.VisibleIssue("parent", "$2")+`
 LEFT JOIN issue_types above ON above.id=parent.type_id
 WHERE i.project_id=$1 AND (t.level=$4 OR o.data#>>'{fields,parent,id}' IS NOT NULL) AND `+access.VisibleIssue("i", "$2")+`
 ORDER BY i.number`, p.id, p.admin, p.site, metadata.SubtaskLevel)
	if err != nil {
		return err
	}
	var id, parent int64
	var number, level, above int
	var name string
	var has bool
	var children, parents, orphans []int64
	labels := []string{}
	_, err = pgx.ForEachRow(rows, []any{&id, &number, &level, &name, &has, &parent, &above}, func() error {
		key := fmt.Sprintf("%s-%d", p.project.Key, number)
		if parent != 0 && fits(level, above) {
			children, parents = append(children, id), append(parents, parent)
			p.add(comes, "Links to parent issues", 1, key)
			return nil
		}
		if has {
			p.add(behind, "Parents in other projects or at another level", 1, key)
		}
		if level == metadata.SubtaskLevel {
			orphans, labels = append(orphans, id), append(labels, typeLabel(name))
			p.add(changes, "Sub-tasks without a parent changed to another type", 1, key)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(orphans) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE issues i SET type_id=$3,labels=CASE WHEN x.label=ANY(i.labels) THEN i.labels ELSE i.labels||x.label END
 FROM unnest($1::bigint[],$2::text[]) x(id,label) WHERE i.id=x.id AND `+access.VisibleIssue("i", "$4"), orphans, labels, p.standard().ID, p.admin); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE issues i SET parent_id=x.parent FROM unnest($1::bigint[],$2::bigint[]) x(id,parent)
 WHERE i.id=x.id AND `+access.VisibleIssue("i", "$3"), children, parents, p.admin)
	return err
}

// saveLinks makes the links whose two ends are here. Jira names a link on both of its
// issues, so one between two projects is made with the project that comes second.
func (p *importProject) saveLinks(ctx context.Context, tx pgx.Tx) error {
	const list = "o.data#>'{fields,issuelinks}'"
	rows, err := tx.Query(ctx, `SELECT i.number,coalesce(l#>>'{type,name}',''),coalesce(l#>>'{type,inward}',''),coalesce(l#>>'{type,outward}',''),
 l#>>'{outwardIssue,id}' IS NOT NULL,i.id,coalesce(other.id,0)
 FROM issues i JOIN jira_originals o ON o.issue_id=i.id
 CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(`+list+`)='array' THEN `+list+` ELSE '[]' END) WITH ORDINALITY a(l,n)
 LEFT JOIN jira_ids m ON m.site=$3 AND m.kind='issue' AND m.jira_id=coalesce(l#>>'{outwardIssue,id}',l#>>'{inwardIssue,id}')
 LEFT JOIN issues other ON other.id=m.local_id::bigint AND other.id<>i.id AND other.archived_at IS NULL
 AND EXISTS(SELECT FROM projects p WHERE p.id=other.project_id AND p.archived_at IS NULL) AND `+access.VisibleIssue("other", "$2")+`
 WHERE i.project_id=$1 AND i.archived_at IS NULL AND `+access.VisibleIssue("i", "$2")+` ORDER BY i.number,n`, p.id, p.admin, p.site)
	if err != nil {
		return err
	}
	type found struct {
		number                int
		name, inward, outward string
		outgoing              bool
		id, other             int64
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (f found, err error) {
		err = row.Scan(&f.number, &f.name, &f.inward, &f.outward, &f.outgoing, &f.id, &f.other)
		return f, err
	})
	if err != nil {
		return err
	}
	kinds, err := metadata.ReadLinkTypes(ctx, tx, p.admin)
	if err != nil {
		return err
	}
	var types, sources, destinations []int64
	seen := map[[3]int64]bool{}
	for _, f := range all {
		key := fmt.Sprintf("%s-%d", p.project.Key, f.number)
		if f.other == 0 {
			p.add(behind, "Links to issues that are not here yet", 1, key)
			continue
		}
		name := shorten(oneLine(f.name), 60)
		if name == "" {
			name = "Link"
		}
		kind, ok := metadata.FindLinkType(kinds, "", name)
		if !ok {
			inward, outward := cmp.Or(shorten(oneLine(f.inward), 60), name), cmp.Or(shorten(oneLine(f.outward), 60), name)
			// The database can find names the same that Go tells apart.
			kind = metadata.LinkType{Name: name}
			if err := tx.QueryRow(ctx, `INSERT INTO issue_link_types(name,inward,outward) VALUES ($1,$2,$3)
 ON CONFLICT (lower(name)) DO UPDATE SET name=issue_link_types.name RETURNING id,inward,outward`, name, inward, outward).Scan(&kind.ID, &kind.Inward, &kind.Outward); err != nil {
				return err
			}
			kinds = append(kinds, kind)
			p.add(comes, "Link types added", 1, "")
		}
		link := [3]int64{kind.ID, f.id, f.other}
		if !f.outgoing {
			link[1], link[2] = f.other, f.id
		}
		if seen[link] || kind.Symmetric() && seen[[3]int64{link[0], link[2], link[1]}] {
			continue
		}
		seen[link] = true
		types, sources, destinations = append(types, link[0]), append(sources, link[1]), append(destinations, link[2])
		p.add(comes, "Links between issues", 1, key)
	}
	// Someone may have made a link to a project that was imported earlier by hand.
	_, err = tx.Exec(ctx, `INSERT INTO issue_links(type_id,source_id,destination_id)
 SELECT x.type,x.source,x.destination FROM unnest($1::bigint[],$2::bigint[],$3::bigint[]) x(type,source,destination)
 JOIN issue_link_types t ON t.id=x.type
 WHERE lower(t.inward)<>lower(t.outward) OR NOT EXISTS(SELECT FROM issue_links l WHERE l.type_id=x.type AND l.source_id=x.destination AND l.destination_id=x.source)
 ON CONFLICT DO NOTHING`, types, sources, destinations)
	return err
}
