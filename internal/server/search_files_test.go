package server

import (
	"strconv"
	"testing"

	"github.com/occupysaas/gidora/internal/attachments"
)

func TestSearchFiles(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	one := ada.want(201, "POST", issuePath, newIssueBody("Files")).at("id").(string)
	two := ada.want(201, "POST", issuePath, newIssueBody("Uploading")).at("id").(string)
	id, err := strconv.ParseInt(two, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := attachments.Stage(t.Context(), s.db, s.mei, id, s.mei, "half.txt"); err != nil {
		t.Fatal(err)
	}
	empty := ada.want(200, "POST", filesPath, form("empty.txt", "text/plain", "")).at(0, "id").(string)
	full := ada.want(200, "POST", filesPath, form("log.txt", "text/plain", "ok")).at(0, "id").(string)

	check := func(c *client, q string, ids ...string) {
		t.Helper()
		body := searchBody(q)
		got := c.want(200, "POST", searchPath, body)
		equal(t, q, len(got.at("issues").([]any)), len(ids))
		for n, id := range ids {
			equal(t, q, got.at("issues", n, "id"), id)
		}
		equal(t, q, c.want(200, "POST", countPath, body).at("count"), float64(len(ids)))
	}
	const with = "attachments IS NOT EMPTY"
	const without = "attachments IS EMPTY"
	check(mei, with, one)
	check(mei, without, two)
	check(noam, with+" OR "+without)
	ada.want(204, "DELETE", filePath+full, "")
	check(mei, "NOT attachments IS NULL", one)

	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	check(mei, with)
	check(noam, with)
	ada.want(204, "DELETE", filePath+empty, "")
	check(ada, without+" ORDER BY key", one, two)
	check(mei, without, two)

	for _, q := range []string{"attachment IS EMPTY", "attachments = EMPTY", "attachments != NULL",
		"attachments IN (a)", "attachments ~ log", "attachments > 0", "attachments IS 'EMPTY'", "ORDER BY attachments"} {
		mei.want(400, "POST", searchPath, searchBody(q))
	}
}
