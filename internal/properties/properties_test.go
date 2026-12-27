package properties

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestCheckKey(t *testing.T) {
	for _, good := range []string{"a", "issue.support", "Key", "a b", "é", strings.Repeat("k", maxKey)} {
		if got := checkKey(good); got != "" {
			t.Errorf("checkKey(%q) = %q", good, got)
		}
	}
	for _, bad := range []string{"", strings.Repeat("k", maxKey+1), "a\nb", "a\x00b", "a\x7fb", "a\u0085b"} {
		if got := checkKey(bad); got == "" {
			t.Errorf("checkKey(%q) was accepted", bad)
		}
	}
}

func TestCompactValue(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"42", "42"},
		{" 42 ", "42"},
		{` { "a" : 1 } `, `{"a":1}`},
		{`"hi"`, `"hi"`},
		{"false", "false"},
		{"[1, 2]", "[1,2]"},
		{"1e400", "1e400"},
		{`{"text":"1e401"}`, `{"text":"1e401"}`},
		{`"` + strings.Repeat("a", maxValue-2) + `"`, `"` + strings.Repeat("a", maxValue-2) + `"`},
	} {
		got, problem := compactValue(json.RawMessage(tc.raw))
		if problem != "" || string(got) != tc.want {
			t.Errorf("compactValue(%q) = %q, %q; want %q", tc.raw, got, problem, tc.want)
		}
	}
	for _, bad := range []string{
		"", "null", " null ", "{", "[1,2", "nope", "1e401", `{"a":[1E+99999]}`, "-1e-401", "1e99999999999999999999",
		`"` + strings.Repeat("a", maxValue-1) + `"`,
	} {
		if _, problem := compactValue(json.RawMessage(bad)); problem == "" {
			t.Errorf("compactValue(%q) was accepted", bad)
		}
	}
}

func TestCheckProperties(t *testing.T) {
	ten := map[string]json.RawMessage{}
	for i := range 10 {
		ten["k"+strconv.Itoa(i)] = json.RawMessage("1")
	}
	values, errs := checkProperties(ten, "properties")
	if len(errs) != 0 || len(values) != 10 {
		t.Errorf("ten properties = %d values, errors %v", len(values), errs)
	}
	eleven := map[string]json.RawMessage{}
	for i := range 11 {
		eleven["k"+strconv.Itoa(i)] = json.RawMessage("1")
	}
	if _, errs := checkProperties(eleven, "properties"); errs["propertyKey"] == "" {
		t.Error("eleven properties were accepted")
	}
	if _, errs := checkProperties(nil, "properties"); errs["properties"] == "" {
		t.Error("an empty map was accepted")
	}
	if _, errs := checkProperties(map[string]json.RawMessage{"": json.RawMessage("1")}, "properties"); errs["propertyKey"] == "" {
		t.Error("an empty key was accepted")
	}
	if _, errs := checkProperties(map[string]json.RawMessage{"a": json.RawMessage("null")}, "properties"); errs["value"] == "" {
		t.Error("a null value was accepted")
	}
}

func TestHasDuplicates(t *testing.T) {
	if hasDuplicates(nil) || hasDuplicates([]int64{1, 2, 3}) || !hasDuplicates([]int64{1, 2, 1}) {
		t.Error("hasDuplicates is wrong")
	}
}
