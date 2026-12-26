package api_test

import (
	"encoding/json"
	"testing"
)

func TestReleased(t *testing.T) {
	t.Run("nothing that callers of the released contract rely on has gone", func(t *testing.T) {
		out, err := tool(t, "oasdiff", "breaking", "--format", "json", "released.yaml", "openapi.yaml")
		if err != nil {
			t.Fatalf("released.yaml and openapi.yaml can't be compared:\n%s", out)
		}
		var changes []struct{ Operation, Path, Text string }
		if err := json.Unmarshal([]byte(out), &changes); err != nil {
			t.Fatalf("oasdiff answered %s: %v", out, err)
		}
		for _, c := range changes {
			t.Errorf("%s %s: %s", c.Operation, c.Path, c.Text)
		}
	})
	t.Run("every name in a dispute is described", func(t *testing.T) {
		names, _ := readContract(t).at("components", "schemas", "Dispute", "properties").value.(map[string]any)
		for name, property := range names {
			if text, _ := property.(map[string]any)["description"].(string); text == "" {
				t.Errorf("%q in a dispute has no description", name)
			}
		}
	})
}
