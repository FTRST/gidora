package server

import (
	"fmt"
	"strings"
	"testing"
)

const filterPath = "/rest/api/3/filter"

func TestPrivateFilters(t *testing.T) {
	s := newSite(t)
	mei, ada := s.signIn("mei@example.com"), s.signIn("ada@example.com")
	s.anonymous().want(401, "GET", filterPath+"/my", "")
	body := `{"name":" Mine ","jql":"project = GONE","favourite":true,"description":"Example"}`
	f := mei.want(200, "POST", filterPath, body)
	id := f.at("id").(string)
	path := filterPath + "/" + id
	if f.at("name") != "Mine" || f.at("owner", "accountId") != s.mei {
		t.Fatal(f.body)
	}
	for _, suffix := range []string{"/my", "/favourite"} {
		if mei.want(200, "GET", filterPath+suffix, "").at(0, "id") != id || len(ada.want(200, "GET", filterPath+suffix, "").body.([]any)) != 0 {
			t.Fatal(suffix)
		}
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		ada.want(404, method, path+"?overrideSharePermissions=true", body)
		if method != "GET" {
			ada.want(404, method, path+"/favourite", "")
		}
	}
	if ada.want(200, "GET", filterPath+"/search?id="+id, "").at("total") != float64(0) {
		t.Fatal("private filter in search")
	}
	other := ada.want(200, "POST", filterPath, body)
	mei.want(404, "GET", filterPath+"/"+other.at("id").(string), "")
	mei.want(200, "PUT", path, `{"name":"Mine","jql":"assignee = currentUser()"}`)
	equal(t, "updated query", mei.want(200, "GET", path, "").at("jql"), "assignee = currentUser()")
	mei.want(200, "PUT", path, body)
	for _, invalid := range []string{`{"name":" "}`, `{"name":"mine"}`, `{"name":"A","jql":"project ="}`, fmt.Sprintf(`{"name":%q}`, strings.Repeat("界", 256))} {
		mei.want(400, "POST", filterPath, invalid)
	}
	for _, field := range []string{"sharePermissions", "subscriptions", "editPermissions", "sharedUsers"} {
		mei.want(400, "PUT", path, fmt.Sprintf(`{"name":"New",%q:[]}`, field))
	}
	mei.want(200, "PUT", path, `{"name":"Old"}`)
	if mei.want(200, "GET", path, "").at("jql") != "project = GONE" {
		t.Fatal("rename lost query")
	}
	if mei.want(200, "DELETE", path+"/favourite", "").at("favourite") != false || mei.want(200, "PUT", path+"/favourite", "").at("favourite") != true {
		t.Fatal("star")
	}
	mei.want(200, "POST", filterPath, `{"name":"Older","jql":""}`)
	mei.want(400, "PUT", path, `{"name":"Older"}`)
	page := mei.want(200, "GET", filterPath+"/search?filterName=OLD&isSubstringMatch=true&maxResults=1&orderBy=-id", "")
	if page.at("total") != float64(2) || page.at("values", 0, "name") != "Older" || page.at("isLast") != false {
		t.Fatal(page.body)
	}
	if mei.want(200, "GET", filterPath+"/search?filterName=old", "").at("total") != float64(1) {
		t.Fatal("exact search")
	}
	mei.want(200, "GET", filterPath+"/search?orderBy=+name", "")
	mei.want(400, "GET", filterPath+"/search?orderBy=unknown", "")
	mei.want(204, "DELETE", path, "")
	mei.want(404, "GET", path, "")
}

func TestFilterLimit(t *testing.T) {
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	if _, err := s.db.Exec(t.Context(), "INSERT INTO filters(owner,name) SELECT $1,n::text FROM generate_series(1,499) n", s.mei); err != nil {
		t.Fatal(err)
	}
	statuses := make(chan int, 2)
	for _, name := range []string{"A", "B"} {
		go func() {
			status, err := mei.send("POST", filterPath, fmt.Sprintf(`{"name":%q}`, name))
			if err != nil {
				t.Error(err)
			}
			statuses <- status
		}()
	}
	a, b := <-statuses, <-statuses
	if min(a, b) != 200 || max(a, b) != 400 {
		t.Fatalf("got %d and %d", a, b)
	}
}
