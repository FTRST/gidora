package server

import (
	"testing"

	"github.com/occupysaas/gidora/internal/jira"
)

func TestJiraKeyCheck(t *testing.T) {
	s, ada, _, _, noam := newIssueSite(t)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOP"}`)
	for _, tt := range []struct {
		viewer, key string
		want        bool
	}{
		{s.ada, "DEMO", true}, {s.mei, "SHOP", true}, {noam, "DEMO", false}, {noam, "SHOP", false}, {s.ada, "OTHER", false},
	} {
		got, err := jira.KeyTaken(t.Context(), s.db, tt.viewer, tt.key)
		if err != nil || got != tt.want {
			t.Errorf("%s taken = %v, %v, want %v", tt.key, got, err, tt.want)
		}
	}
}
