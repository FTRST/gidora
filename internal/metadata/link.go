package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

// LinkType is a kind of link between issues. The page of the source shows
// Outward, such as "blocks", and that of the destination Inward.
type LinkType struct {
	ID                    int64
	Name, Inward, Outward string
}

// ReadLinkTypes returns the kinds of links, or none for people who can't see any project.
func ReadLinkTypes(ctx context.Context, db Querier, viewer string) ([]LinkType, error) {
	rows, err := db.Query(ctx, `SELECT id, name, inward, outward FROM issue_link_types
		WHERE EXISTS (SELECT visible_projects($1)) OR EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)
		ORDER BY lower(name)`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LinkType])
}

// FindLinkType returns the kind with this ID, or if id is empty, with this name.
func FindLinkType(all []LinkType, id, name string) (LinkType, bool) {
	for _, t := range all {
		if id != "" && strconv.FormatInt(t.ID, 10) == id || id == "" && strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return LinkType{}, false
}

// Symmetric says whether a link reads the same from both ends.
func (t LinkType) Symmetric() bool { return strings.EqualFold(t.Inward, t.Outward) }

// API returns the kind in the API's format.
func (t LinkType) API(origin string) api.IssueLinkType {
	return api.IssueLinkType{
		Id: ptr(strconv.FormatInt(t.ID, 10)), Name: &t.Name, Inward: &t.Inward, Outward: &t.Outward,
		Self: ptr(fmt.Sprintf("%s/rest/api/3/issueLinkType/%d", origin, t.ID)),
	}
}
