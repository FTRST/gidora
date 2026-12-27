package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

const fieldLists = "/rest/api/3/config/fieldschemes"

func TestFieldLists(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	p := projectID(ada, "DEMO")
	f := addField(ada, "textfield")
	key := newTask(mei, "DEMO", "Task", `,"`+f+`":"kept"`)
	path := "/rest/api/3/projects/fields?projectId=" + p + "&workTypeId=1&fieldId=" + f
	noam.want(404, "GET", path, "")
	mei.want(403, "GET", fieldLists, "")
	mei.want(403, "PUT", fieldLists+"/fields", "{}")
	ada.want(400, "POST", fieldLists, `{"name":"a\u0000b"}`)
	id := fmt.Sprint(ada.want(200, "POST", fieldLists, `{"name":"Small"}`).at("id"))
	one := fieldLists + "/" + id
	assign := func(id string) { ada.want(204, "PUT", fieldLists+"/projects", `{"`+id+`":{"projectIds":[`+p+`]}}`) }
	assign(id)
	equal(t, "hidden", mei.value(key, f), nil)
	equal(t, "hidden from search", mei.want(200, "POST", countPath, searchBody("Extra ~ kept")).at("count"), 0.0)
	ada.want(409, "POST", contextsOf(f), `{"name":"Private","projectIds":["`+p+`"]}`)
	equal(t, "no field", mei.want(200, "GET", path, "").at("total"), 0.0)
	ada.want(400, "DELETE", one, "")
	ada.want(400, "DELETE", fieldLists+"/fields", `{"summary":{"schemeIds":[`+id+`]}}`)
	ada.want(404, "PUT", fieldLists+"/fields", `{"`+f+`":[{"schemeIds":[`+id+`,999999]}]}`)
	equal(t, "rollback", mei.value(key, f), nil)
	ada.want(204, "PUT", fieldLists+"/fields", `{"`+f+`":[{"schemeIds":[`+id+`],"restrictedToWorkTypes":[1]}]}`)
	equal(t, "restored", mei.value(key, f), "kept")
	equal(t, "found again", mei.want(200, "POST", countPath, searchBody("Extra ~ kept")).at("count"), 1.0)
	equal(t, "type", ada.want(200, "GET", one+"/fields?fieldId="+f, "").at("values", 0, "restrictedToWorkTypes", 0), "1")
	equal(t, "other type", mei.want(200, "GET", strings.Replace(path, "workTypeId=1", "workTypeId=2", 1), "").at("total"), 0.0)
	params := fieldLists + "/fields/parameters"
	ada.want(204, "PUT", params, `{"`+f+`":[{"schemeIds":[`+id+`],"parameters":{"isRequired":true,"description":"Explain"}}]}`)
	equal(t, "audit", s.count("SELECT count(*) FROM audit_entries WHERE object_type='field_parameters'"), 1)
	equal(t, "private", s.count("SELECT count(*) FROM audit_entries WHERE changes::text LIKE '%Explain%'"), 0)
	equal(t, "required", mei.want(200, "GET", path, "").at("values", 0, "isRequired"), true)
	mei.want(400, "POST", issuePath, newIssueBody("Missing"))
	mei.want(400, "PUT", issuePath+"/"+key, `{"fields":{"`+f+`":null}}`)
	ada.want(204, "PUT", params, `{"`+f+`":[{"schemeIds":[`+id+`],"workTypeParameters":[{"workTypeId":1,"isRequired":false}]}]}`)
	newTask(mei, "DEMO", "Task", "")
	ada.want(204, "DELETE", params, `{"`+f+`":[{"schemeId":`+id+`,"workTypeIds":[1],"parameters":["isRequired"]}]}`)
	mei.want(400, "POST", issuePath, newIssueBody("Missing"))
	equal(t, "assigned", ada.want(200, "GET", one+"/projects", "").at("values", 0, "id"), p)
	equal(t, "field", ada.want(200, "GET", fieldPath+"/"+f+"/association/project", "").at("values", 0, "projectId"), p)
	clone := fmt.Sprint(ada.want(200, "POST", one+"/clone", `{"name":"Copied"}`).at("id"))
	equal(t, "copied", ada.want(200, "GET", fieldLists+"/"+clone+"/fields/"+f+"/parameters", "").at("parameters", "description"), "Explain")
	assign(clone)
	equal(t, "reassignment logged", s.count("SELECT count(*) FROM audit_entries WHERE object_type='field_scheme_projects' AND action='changed'"), 1)
	assign("1")
	ada.want(200, "DELETE", one, "")
}

func TestReplaceOption(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	f := addField(ada, "multiselect")
	ctx, red, green := addContext(ada, f, "Here", projectID(ada, "DEMO"))
	key := newTask(mei, "DEMO", "Task", `,"`+f+`":[{"id":"`+red+`"},{"id":"`+green+`"}]`)
	path := contextsOf(f) + "/" + ctx + "/option/" + red + "/issue?replaceWith=" + green
	other := newTask(mei, "DEMO", "Task", `,"`+f+`":[{"id":"`+red+`"}]`)
	archived := newTask(mei, "DEMO", "Task", `,"`+f+`":[{"id":"`+red+`"}]`)
	ada.archive(archived)
	mei.want(403, "DELETE", path, "")
	ada.want(400, "DELETE", path+"&jql=none", "")
	ada.want(303, "DELETE", path+"&jql=key="+key, "")
	equal(t, "filter", mei.want(200, "GET", issuePath+"/"+other, "").at("fields", f, 0, "id"), red)
	ada.want(303, "DELETE", path, "")
	equal(t, "archived", mei.want(200, "GET", issuePath+"/"+archived, "").at("fields", f, 0, "id"), red)
	equal(t, "deduplicated", len(mei.value(key, f).([]any)), 1)
	equal(t, "history", mei.want(200, "GET", issuePath+"/"+key+"/changelog", "").at("values", 0, "items", 0, "toString"), "Green")
}

func TestFieldListViews(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	p, other := projectID(ada, "DEMO"), newShop(ada)
	f := addField(ada, "select")
	addContext(ada, f, "Local", p)
	key := newTask(mei, "DEMO", "Task", `,"`+f+`":{"value":"Red"}`)
	lists := ada.want(200, "GET", fieldLists+"?projectId="+p, "")
	equal(t, "local", lists.at("total"), 1.0)
	equal(t, "view", ada.want(200, "GET", fieldLists+"/-"+p, "").at("id"), "-"+p)
	equal(t, "other", ada.want(200, "GET", fieldLists+"/projects?projectId="+other, "").at("values", 0, "schemeId"), 1.0)
	ada.want(409, "PUT", fieldLists+"/projects", `{"1":{"projectIds":[`+p+`]}}`)
	direct := `{"fields":[{"type":"FIELD_ID","identifier":"` + f + `"}],"associationContexts":[{"type":"PROJECT_ID","identifier":` + other + `}]}`
	ada.want(204, "DELETE", fieldPath+"/association", direct)
	equal(t, "local survives", mei.want(200, "GET", issuePath+"/"+key, "").at("fields", f, "value"), "Red")
	equal(t, "only one", ada.want(200, "GET", fieldPath+"/"+f+"/association/project", "").at("total"), 1.0)
	ada.want(204, "PUT", fieldPath+"/association", direct)
	equal(t, "both", ada.want(200, "GET", fieldPath+"/"+f+"/association/project", "").at("total"), 2.0)
	ada.want(400, "PUT", fieldLists+"/fields", `{"`+f+`":[{"schemeIds":[`+strings.Repeat("1,", 50)+`1]}]}`)
	ada.want(400, "PUT", fieldLists+"/fields/parameters", `{"`+f+`":[{"schemeIds":[1],"parameters":{"description":"a\u0000b"}}]}`)
	ada.want(400, "DELETE", fieldLists+"/fields/parameters", `{"`+f+`":[{"schemeId":1,"workTypeIds":[`+strings.Repeat("1,", 50)+`2],"parameters":["description","isRequired"]}]}`)
}

func TestFieldListUpgrade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := pgx.Connect(ctx, storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	run := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob("../store/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(file, "_field_schemes.sql") {
			run(string(sql))
			continue
		}
		run(`INSERT INTO users(account_id,email,display_name,password_hash,administrator) VALUES('ada','ada@example.com','Ada Bello','',true);
  INSERT INTO projects(key,name,lead_account_id) VALUES('DEMO','Demo','ada'),('SHOP','Shop','ada');
  INSERT INTO issues(project_id,number,type_id,status_id,priority_id,summary,reporter_account_id,rank)
   SELECT p.id,n,n,1,3,'Example','ada',n FROM projects p,generate_series(1,2) n;
  INSERT INTO custom_fields(name,kind) VALUES('Local','textfield'),('Everywhere','textfield'),('Limited','textfield');
  INSERT INTO field_contexts(field_id,all_projects,type_ids,default_value)
   SELECT id,name<>'Limited','{}','First' FROM custom_fields;
  INSERT INTO field_contexts(field_id,all_projects,type_ids,default_value)
   SELECT id,false,'{2}','Second' FROM custom_fields WHERE name='Local';
  INSERT INTO field_context_projects(field_id,context_id,project_id)
   SELECT c.field_id,c.id,p.id FROM field_contexts c CROSS JOIN projects p WHERE NOT c.all_projects AND p.key='DEMO';
  INSERT INTO custom_values(issue_id,field_id,position,short_text) SELECT i.id,f.id,1,'Kept' FROM issues i CROSS JOIN custom_fields f;`)
		snapshot := func() string {
			var data string
			err := db.QueryRow(ctx, `SELECT jsonb_agg(jsonb_build_array(i.id,v.field_id,v.short_text,c.id,c.default_value,
    `+fields.Exists("v.field_id", "i")+`,v.field_id IN (SELECT field_id FROM fields_everywhere)) ORDER BY i.id,v.field_id)::text
    FROM issues i JOIN custom_values v ON v.issue_id=i.id
    LEFT JOIN field_contexts c ON c.id IN (SELECT field_context(v.field_id,i.project_id,i.type_id))
    WHERE `+access.VisibleIssue("i", "$1")+" AND "+access.Listed("i"), "ada").Scan(&data)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		before := snapshot()
		if before == "" {
			t.Fatal("no values to migrate")
		}
		run(string(sql))
		equal(t, "contexts, defaults and stored values", snapshot(), before)
		return
	}
	t.Fatal("missing migration")
}
