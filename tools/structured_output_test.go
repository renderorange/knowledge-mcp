package tools

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/renderorange/knowledge-mcp/knowledge"
	"github.com/renderorange/knowledge-mcp/projects"
)

// The listing tools answer in a shape a caller can index into. A prose block
// forces every caller to parse text to recover data the server already held,
// and a caller that treats the text as a list gets an empty result instead of
// an error (issue #58).

func TestListProjectsReturnsStructuredJSON(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"app", "lib"} {
		dir := filepath.Join(root, name)
		knowledge.EnsureDir(filepath.Join(dir, "knowledge"))
		kf := &knowledge.KnowledgeFile{Project: name, Version: 1, Entries: []knowledge.Entry{}}
		knowledge.Save(knowledge.CategoryFilePath(filepath.Join(dir, "knowledge"), "conventions"), kf)
	}

	resolver, _, err := projects.Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}

	result, err := ListProjectsHandler(resolver)(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("list_projects error: %v", err)
	}
	if result.IsError {
		t.Fatalf("list_projects returned an error: %s", extractTextContent(t, result))
	}

	var payload struct {
		Projects []struct {
			Name      string `json:"name"`
			Qualifier string `json:"qualifier"`
			Path      string `json:"path"`
			Address   string `json:"address"`
			Kind      string `json:"kind"`
			Ambiguous bool   `json:"ambiguous"`
		} `json:"projects"`
		OrgRoots []struct {
			Name string `json:"name"`
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"org_roots"`
	}

	text := extractTextContent(t, result)
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("list_projects did not return parseable JSON: %v\ngot: %s", err, text)
	}

	if len(payload.Projects) != 2 {
		t.Fatalf("expected 2 projects, got %d: %s", len(payload.Projects), text)
	}

	seen := map[string]bool{}
	for _, p := range payload.Projects {
		seen[p.Name] = true
		if p.Path == "" {
			t.Errorf("project %q has no path", p.Name)
		}
		if p.Address == "" {
			t.Errorf("project %q has no address", p.Name)
		}
		if p.Kind != "project" {
			t.Errorf("project %q kind = %q, want project", p.Name, p.Kind)
		}
	}
	if !seen["app"] || !seen["lib"] {
		t.Errorf("expected app and lib, got %v", seen)
	}
}

// The filter a caller naturally writes must work: no string handling, no
// parsing of a display format.
func TestListProjectsIsFilterableByPath(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	knowledge.EnsureDir(filepath.Join(dir, "knowledge"))
	kf := &knowledge.KnowledgeFile{Project: "app", Version: 1, Entries: []knowledge.Entry{}}
	knowledge.Save(knowledge.CategoryFilePath(filepath.Join(dir, "knowledge"), "conventions"), kf)

	resolver, _, err := projects.Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}

	result, err := ListProjectsHandler(resolver)(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("list_projects error: %v", err)
	}

	var payload struct {
		Projects []struct {
			Path string `json:"path"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(extractTextContent(t, result)), &payload); err != nil {
		t.Fatalf("not JSON: %v", err)
	}

	matches := 0
	for _, p := range payload.Projects {
		if p.Path == dir {
			matches++
		}
	}
	if matches != 1 {
		t.Fatalf("expected to be able to filter by path, found %d matches in %+v", matches, payload.Projects)
	}
}

// An org root is not a project. A caller that iterates projects must not stumble
// over a root that has no knowledge store of its own.
func TestListProjectsSeparatesOrgRoots(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	knowledge.EnsureDir(filepath.Join(dir, "knowledge"))
	kf := &knowledge.KnowledgeFile{Project: "app", Version: 1, Entries: []knowledge.Entry{}}
	knowledge.Save(knowledge.CategoryFilePath(filepath.Join(dir, "knowledge"), "conventions"), kf)

	resolver, _, err := projects.Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}

	result, err := ListProjectsHandler(resolver)(context.Background(), mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("list_projects error: %v", err)
	}

	var payload struct {
		Projects []struct {
			Kind string `json:"kind"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(extractTextContent(t, result)), &payload); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	for _, p := range payload.Projects {
		if p.Kind == "org" {
			t.Errorf("org root leaked into the projects list: %s", extractTextContent(t, result))
		}
	}
}

func TestListKnowledgeReturnsStructuredJSON(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "test")
	agentsDir := filepath.Join(dir, "knowledge")
	knowledge.EnsureDir(agentsDir)

	kf := &knowledge.KnowledgeFile{
		Project: "test",
		Version: 1,
		Entries: []knowledge.Entry{
			{
				ID:      "conv-001",
				Summary: "Use tabs",
				Detail:  "Tabs everywhere",
				Rule:    "ALWAYS use tabs",
				Source:  "review",
				Date:    "2026-01-01",
			},
			{
				ID:      "conv-002",
				Summary: "Prefer small functions",
				Detail:  "Keep them short",
				Source:  "review",
				Date:    "2026-01-02",
			},
		},
	}
	knowledge.Save(knowledge.CategoryFilePath(agentsDir, "conventions"), kf)

	resolver, _, err := projects.Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}
	idx := newIndexReady(t)
	defer idx.Close()

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"project": "test"}

	result, err := ListHandler(resolver, idx)(context.Background(), req)
	if err != nil {
		t.Fatalf("list_knowledge error: %v", err)
	}
	if result.IsError {
		t.Fatalf("list_knowledge returned an error: %s", extractTextContent(t, result))
	}

	var payload struct {
		Constraints []struct {
			ID       string `json:"id"`
			Rule     string `json:"rule"`
			Category string `json:"category"`
			Project  string `json:"project"`
		} `json:"constraints"`
		Entries []struct {
			ID       string `json:"id"`
			Summary  string `json:"summary"`
			Category string `json:"category"`
			Project  string `json:"project"`
		} `json:"entries"`
	}

	text := extractTextContent(t, result)
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("list_knowledge did not return parseable JSON: %v\ngot: %s", err, text)
	}

	if len(payload.Constraints) != 1 {
		t.Fatalf("expected 1 constraint, got %d: %s", len(payload.Constraints), text)
	}
	if payload.Constraints[0].ID != "conv-001" {
		t.Errorf("constraint id = %q, want conv-001", payload.Constraints[0].ID)
	}
	if payload.Constraints[0].Category != "conventions" {
		t.Errorf("constraint category = %q, want conventions", payload.Constraints[0].Category)
	}

	if len(payload.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d: %s", len(payload.Entries), text)
	}
	if payload.Entries[0].ID != "conv-002" {
		t.Errorf("entry id = %q, want conv-002", payload.Entries[0].ID)
	}
	if payload.Entries[0].Project == "" {
		t.Error("entry has no project; a merged global+local list must say which store an entry came from")
	}
}

// A declared schema is the difference between a contract and a convention.
// Without it the caller discovers the shape by trial, which is the bug.
func TestListingToolsDeclareOutputSchema(t *testing.T) {
	for _, spec := range Registry {
		if spec.Name != ToolListProjects && spec.Name != ToolListKnowledge {
			continue
		}
		tool := spec.MCPTool()
		schema, err := json.Marshal(tool.OutputSchema)
		if err != nil {
			t.Fatalf("%s: cannot marshal output schema: %v", spec.Name, err)
		}
		if string(schema) == "null" || string(schema) == "" || string(schema) == "{}" {
			t.Errorf("%s declares no output schema: %s", spec.Name, schema)
		}
		if !strings.Contains(string(schema), "properties") {
			t.Errorf("%s output schema has no properties: %s", spec.Name, schema)
		}
	}
}
