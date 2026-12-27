package server

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// The picker takes different ways through the database, depending on the text and
// on whether there is an index. All must find what a simple search in Go finds.
func TestPartsOfIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SECRET","name":"Secret"}`)
	summaries := []string{"Invoice for 12 dakar", "100% of it", "snake_case", `back\slash`, "Größe ÄNDERN", "חשבונית חדשה", "demo 1", "2 invoices", "plain"}
	keys := []string{}
	for i, summary := range summaries {
		ada.want(201, "POST", issuePath, newIssueBody(summary))
		ada.want(201, "POST", issuePath, strings.Replace(newIssueBody(summary), "DEMO", "SECRET", 1))
		keys = append(keys, "DEMO-"+strconv.Itoa(i+1))
	}
	search := func() {
		t.Helper()
		for _, text := range []string{"", "i", "in", "inv", "INVOICE", "oice for", "1", "12", "12 d", "100%", "%", "_", "snake_", "ke_c", "e%c", `\`, `ack\sl`,
			"größe ä", "ändern", "בונית", "demo", "demo-", "DEMO-1", "demo-2 1", "mo-3 snake", "emo 1", "8 2 inv", "-4", "-4 back", "o-", "secret", " plain", "nothing"} {
			var want []string
			for i, key := range keys {
				if strings.Contains(strings.ToLower(key+" "+summaries[i]), strings.ToLower(text)) {
					want = append(want, key)
				}
			}
			var got []string
			for _, issue := range mei.want(200, "GET", issuePath+"/picker?query="+url.QueryEscape(text), "").at("sections", 0, "issues").([]any) {
				got = append(got, issue.(map[string]any)["key"].(string))
			}
			if text == "DEMO-1" {
				equal(t, "first", got[0], "DEMO-1")
			}
			slices.Sort(got)
			slices.Sort(want)
			same(t, strconv.Quote(text), got, want...)
			if text != "" {
				values := mei.suggested("key", text)
				slices.Sort(values)
				same(t, "suggestions for "+strconv.Quote(text), values, want...)
			}
		}
	}
	search()
	if _, err := s.db.Exec(t.Context(), "DROP INDEX issues_summary_part"); err != nil {
		t.Fatal(err)
	}
	search()
}

func TestSummaryIndex(t *testing.T) {
	t.Parallel()
	address := storetest.URL(t)
	exists := func() (found bool) {
		t.Helper()
		db, err := store.Open(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRow(t.Context(), "SELECT to_regclass('issues_summary_part') IS NOT NULL").Scan(&found); err != nil {
			t.Fatal(err)
		}
		// Someone may move the extension, or add it only later.
		if _, err := db.Exec(t.Context(), "DROP EXTENSION pg_trgm CASCADE; CREATE SCHEMA IF NOT EXISTS extra; CREATE EXTENSION pg_trgm SCHEMA extra"); err != nil {
			t.Fatal(err)
		}
		return found
	}
	equal(t, "index in a new database", exists(), true)
	equal(t, "index with the extension elsewhere", exists(), true)
}

func TestPeopleWithTheSameName(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	twin := s.addUser("twin@example.com", "MEI tanaka", false)
	s.signIn("ada@example.com").want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+twin, "")
	want := []string{s.mei, twin}
	slices.Sort(want)
	same(t, "people", mei.suggested("assignee", "tanaka"), want...)
}

func TestLabelPages(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("x"), `"summary"`, `"labels":["Shop","ui","shopping"],"summary"`, 1))
	page := mei.want(200, "GET", "/rest/api/3/label?query=SHOP&startAt=1&maxResults=1", "")
	equal(t, "total", page.at("total"), 2.0)
	equal(t, "label", page.at("values", 0), "shopping")
	past := mei.want(200, "GET", "/rest/api/3/label?query=shop&startAt=5", "")
	equal(t, "total past the end", past.at("total"), 2.0)
	equal(t, "labels past the end", len(past.at("values").([]any)), 0)
}
