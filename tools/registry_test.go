package tools

import (
	"strings"
	"testing"
)

func TestProjectToolDescriptionsMentionRequiredProjectAndGlobal(t *testing.T) {
	for _, name := range []string{ToolQueryKnowledge, ToolListKnowledge} {
		var desc string
		for _, spec := range Registry {
			if spec.Name == name {
				desc = spec.Description
			}
		}
		for _, want := range []string{"Requires project", `"_global"`} {
			if !strings.Contains(desc, want) {
				t.Errorf("%s description missing %q: %q", name, want, desc)
			}
		}
	}
}

func TestRegistryComplete(t *testing.T) {
	want := map[string]bool{
		"init_knowledge": true, "write_knowledge": true, "query_knowledge": true,
		"list_knowledge": true, "update_knowledge": true, "list_projects": true,
		"reindex_knowledge": true,
	}
	seen := map[string]bool{}
	for _, spec := range Registry {
		if seen[spec.Name] {
			t.Fatalf("duplicate tool %q", spec.Name)
		}
		seen[spec.Name] = true
		if spec.Description == "" || spec.Purpose == "" {
			t.Errorf("tool %q missing description/purpose", spec.Name)
		}
		if !want[spec.Name] {
			t.Errorf("unexpected tool %q", spec.Name)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("missing tool %q", name)
		}
	}
}
