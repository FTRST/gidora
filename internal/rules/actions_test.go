package rules

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func action(key, parameters string) string {
	return `{"ruleKey":"` + key + `","parameters":{` + parameters + `}}`
}

func TestParseActions(t *testing.T) {
	assign := func(parameters string) string { return action(ChangeAssignee, parameters) }
	update := func(parameters string) string { return action(UpdateField, parameters) }
	fine := update(`"field":"labels","mode":"append","value":"a b"`)
	for _, empty := range []string{"", "null", `""`, "[]", "{}"} {
		if got, err := ParseActions("Ship", json.RawMessage(empty)); err != nil || got != nil {
			t.Errorf("%q gave %v, %v", empty, got, err)
		}
	}
	got, err := ParseActions("Ship", json.RawMessage(`[`+assign(`"type":"to-selected-user","accountId":"mei"`)+`,`+fine+`,{"id":"7","ruleKey":"system:change-assignee","parameters":{"type":"to-unassigned","accountId":""}}]`))
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	if fmt.Sprintf("%v %v %v %v", got[0].Parameters, got[1].Parameters, *got[2].ID, got[2].Parameters) != "map[accountId:mei type:to-selected-user] map[field:labels mode:append value:a b] 7 map[type:to-unassigned]" {
		t.Error("read", got[0], got[1], got[2])
	}
	for name, bad := range map[string]string{
		"not a list":        fine,
		"text":              `"x"`,
		"no action":         `[null]`,
		"another rule":      `[` + action("system:copy-value-from-other-field", `"sourceFieldKey":"labels"`) + `]`,
		"no rule":           `[{"parameters":{"type":"to-unassigned"}}]`,
		"no parameters":     `[{"ruleKey":"system:change-assignee"}]`,
		"unknown type":      `[` + assign(`"type":"to-lead"`) + `]`,
		"nobody chosen":     `[` + assign(`"type":"to-selected-user"`) + `]`,
		"person too many":   `[` + assign(`"type":"to-unassigned","accountId":"mei"`) + `]`,
		"unknown mode":      `[` + update(`"field":"labels","mode":"prepend","value":"a"`) + `]`,
		"no mode":           `[` + update(`"field":"labels","value":"a"`) + `]`,
		"other parameter":   `[` + update(`"field":"labels","mode":"append","value":"a","notify":"true"`) + `]`,
		"value not text":    `[` + update(`"field":"labels","mode":"append","value":["a"]`) + `]`,
		"null character":    `[` + update(`"field":"labels","mode":"append","value":"a\u0000"`) + `]`,
		"other letters":     `[{"RuleKey":"system:change-assignee","parameters":{"type":"to-unassigned"}}]`,
		"ID not text":       `[{"id":7,"ruleKey":"system:change-assignee","parameters":{"type":"to-unassigned"}}]`,
		"too many":          `[` + strings.Repeat(fine+",", 20) + fine + `]`,
		"parameters a list": `[{"ruleKey":"system:change-assignee","parameters":[]}]`,
	} {
		_, err := ParseActions("Ship", json.RawMessage(bad))
		if err == nil || !strings.Contains(err.Error(), `Actions of the move "Ship"`) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
