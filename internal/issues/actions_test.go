package issues

import (
	"testing"

	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/rules"
)

func TestCheckActionPriorityOffer(t *testing.T) {
	action := rules.Action{Key: rules.UpdateField, Parameters: map[string]string{"field": "priority", "mode": "replace", "value": "2"}}
	low := metadata.Priority{Entry: metadata.Entry{ID: 1, Name: "Low"}}
	if _, message := CheckAction(action, nil, nil, []metadata.Priority{low}); message == "" {
		t.Error("accepted a priority that the project doesn't offer")
	}
	high := metadata.Priority{Entry: metadata.Entry{ID: 2, Name: "High"}}
	if _, message := CheckAction(action, nil, nil, []metadata.Priority{low, high}); message != "" {
		t.Errorf("refused an offered priority: %s", message)
	}
	if _, message := CheckAction(rules.Action{Key: rules.UpdateField, Parameters: map[string]string{"field": "priority", "mode": "replace", "value": ""}}, nil, nil, []metadata.Priority{low}); message != "Every issue has a priority." {
		t.Errorf("empty priority: %q", message)
	}
}
