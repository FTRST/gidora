package jira

import (
	"bytes"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/jira/jiratest"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// The names decide, also when administrators changed the types.
func TestImportIssueTypes(t *testing.T) {
	ctx := t.Context()
	db := storetest.New(t)
	c := fake(t, &jiratest.Site{})
	if _, err := db.Exec(ctx, `INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES('admin','ada@example.com','Ada Bello','',true);
 UPDATE issue_types SET name='Job' WHERE id=1;
 INSERT INTO issue_types(id,name) VALUES(50,'epic'),(51,'Sub-task');
 INSERT INTO issue_type_scheme_items(scheme_id,type_id,position) VALUES(1,50,4)`); err != nil {
		t.Fatal(err)
	}
	const other, task = "Issues changed to another type with a type label", "Issues changed to Task with a type label"
	for _, run := range []func(*bytes.Buffer) error{
		func(out *bytes.Buffer) error { return c.Check(ctx, []string{"SHOP"}, "", db, out) },
		func(out *bytes.Buffer) error { return c.Import(ctx, []string{"SHOP"}, "", "", db, out) },
	} {
		var out bytes.Buffer
		if err := run(&out); err != nil {
			t.Fatal(err)
		}
		if text := out.String(); !strings.Contains(text, other) || strings.Contains(text, task) || !strings.Contains(text, "Issues keeping their type") {
			t.Errorf("report: %s", text)
		}
	}
	var got string
	if err := db.QueryRow(ctx, `SELECT string_agg(DISTINCT lower(concat_ws(' ',t.name,CASE WHEN 'jira-type-sub-task'=ANY(i.labels) THEN 'labelled' END)),',')
 FROM issues i JOIN issue_types t ON t.id=i.type_id WHERE i.project_id IN (SELECT visible_projects('admin'))`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	// Sub-task exists, but the project doesn't offer it.
	if got != "epic,job labelled" {
		t.Errorf("types = %q", got)
	}
}
