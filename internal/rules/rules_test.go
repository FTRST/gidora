package rules

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func rule(parameters string) string {
	return `{"ruleKey":"system:restrict-issue-transition","parameters":{` + parameters + `}}`
}

func group(operation, conditions, groups string) string {
	return `{"operation":"` + operation + `","conditions":[` + conditions + `],"conditionGroups":[` + groups + `]}`
}

func TestCheck(t *testing.T) {
	mei := Person{AccountID: "mei", Active: true, Assignee: true, Roles: []string{"2"}, Groups: []string{"g"}, Granted: []string{"EDIT_ISSUES", "MODIFY_REPORTER"}}
	yes, no := rule(`"roleIds":"2"`), rule(`"roleIds":"3"`)
	for _, c := range []struct {
		conditions string
		ok         bool
		needs      string
	}{
		{group("ANY", yes+","+no, ""), true, ""},
		{group("ALL", yes+","+no, ""), false, "[[{projectRole 3}]]"},
		{group("ALL", yes+","+rule(`"accountIds":"allow-assignee"`), ""), true, ""},
		// One name of a rule is enough, also under ALL.
		{group("ALL", rule(`"roleIds":"2,3"`), ""), true, ""},
		{group("ALL", rule(`"roleIds":"3","groupIds":"g"`), ""), true, ""},
		{group("ANY", rule(`"accountIds":"allow-reporter,noam,lea"`), ""), false, "[[{reporter } {user }]]"},
		{group("ANY", rule(`"accountIds":"mei"`), ""), true, ""},
		{group("ANY", rule(`"permissionKeys":"EDIT_ISSUES"`), ""), true, ""},
		{group("ANY", rule(`"permissionKeys":"DELETE_ISSUES"`), ""), false, "[[{permission DELETE_ISSUES}]]"},
		{group("ALL", yes, group("ANY", no+","+rule(`"groupIds":"x"`), "")), false, "[[{projectRole 3} {group x}]]"},
		{group("ANY", no, group("ALL", yes+","+no, "")), false, "[[{projectRole 3}]]"},
		{group("ANY", no, group("ALL", no+","+rule(`"groupIds":"x"`), "")), false, "[[{other }]]"},
		{group("ALL", no, group("ANY", yes, "")), false, "[[{projectRole 3}]]"},
		{group("ALL", no+","+no, ""), false, "[[{projectRole 3}]]"},

		// Nothing stored that is unknown lets anyone through.
		{`{}`, false, "[[{other }]]"},
		{group("ANY", "", ""), false, "[[{other }]]"},
		{group("ALL", "", ""), false, "[[{other }]]"},
		{group("any", yes, ""), false, "[[{other }]]"},
		{group("", yes, ""), false, "[[{other }]]"},
		{group("ALL", yes, group("ALL", "", "")), false, "[[{other }]]"},
		{group("ANY", `{"ruleKey":"system:other","parameters":{"roleIds":"2"}}`, ""), false, "[[{other }]]"},
		{group("ANY", rule(""), ""), false, "[[{other }]]"},
		{group("ANY", rule(`"roleIds":""`), ""), false, "[[{other }]]"},
		{group("ANY", rule(`"roleIds":"2","denyUserCustomFields":"customfield_10001"`), ""), false, "[[{other }]]"},
		{group("ANY", rule(`"permissionKeys":"USER_PICKER,MODIFY_REPORTER"`), ""), false, "[[{permission USER_PICKER} {permission MODIFY_REPORTER}]]"},
	} {
		var g Group
		if err := json.Unmarshal([]byte(c.conditions), &g); err != nil {
			t.Fatal(err)
		}
		needs, ok := g.Check(mei)
		got := ""
		if !ok {
			got = fmt.Sprint(needs)
		}
		if ok != c.ok || got != c.needs {
			t.Errorf("%s = %v %s, want %v %s", c.conditions, ok, got, c.ok, c.needs)
		}
		inactive := mei
		inactive.Active = false
		if _, ok := g.Check(inactive); ok {
			t.Errorf("%s lets an inactive person through", c.conditions)
		}
	}
	if _, ok := (*Group)(nil).Check(mei); !ok {
		t.Error("a move without conditions is refused")
	}
	admin := Person{Active: true, Administrator: true}
	g := Group{Operation: "ANY", Conditions: []Rule{{Key: restrict, Parameters: map[string]string{Permissions: "DELETE_ISSUES"}}}}
	if _, ok := g.Check(admin); !ok {
		t.Error("an administrator has the permission")
	}
}

func TestParse(t *testing.T) {
	good := rule(`"roleIds":"2"`)
	for _, none := range []string{``, `null`, `{}`, `[]`, `""`, `{"operation":"ALL"}`, group("ANY", "", "")} {
		if g, err := Parse(json.RawMessage(none)); g != nil || err != nil {
			t.Errorf("%s = %v %v", none, g, err)
		}
	}
	g, err := Parse(json.RawMessage(group("ALL", rule(`"groupIds":"b, a,b","accountIds":"allow-assignee,mei"`), group("ANY", good, group("ALL", rule(`"roleIds":"3"`), "")))))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(g.Names(Roles), g.Names(Groups), g.Names(Accounts)); got != "[2 3] [a b] [mei]" {
		t.Error(got)
	}
	many := func(n int) string {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprint(i + 1)
		}
		return strings.Join(ids, ",")
	}
	if _, err := Parse(json.RawMessage(group("ANY", rule(`"roleIds":"`+many(maxNames)+`"`), ""))); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{
		`"ANY"`, `true`, `[` + good + `]`,
		`{"conditions":[` + good + `]}`,
		group("any", good, ""),
		`{"operation":"ANY","Conditions":[` + good + `]}`,
		`{"operation":"ANY","conditions":[` + good + `],"Conditions":[]}`,
		`{"operation":"ANY","conditions":{}}`,
		group("ANY", good, group("ANY", "", "")),
		group("ANY", "", `null`),
		group("ANY", good, group("ANY", good, group("ANY", good, group("ANY", good, "")))),
		group("ANY", rule(`"roleIds":"`+many(maxNames)+`"`)+","+good, ""),
		group("ANY", `{"ruleKey":"system:restrict-issue-transition","parameters":{"roleIds":"2"},"disabled":true}`, ""),
		group("ANY", rule(`"RoleIds":"2"`), ""),
		group("ANY", rule(`"roleIds":"2,,3"`), ""),
		group("ANY", rule(`"permissionKeys":"edit_issues"`), ""),
		group("ANY", rule(`"permissionKeys":"ADMINISTER"`), ""),
		group("ANY", rule(`"permissionKeys":"USER_PICKER"`), ""),
		group("ANY", rule(`"permissionKeys":"MODIFY_REPORTER"`), ""),
		group("ANY", rule(`"accountIds":"me\u0000i"`), ""),
	} {
		if g, err := Parse(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted as %v", bad, g)
		}
	}
}
