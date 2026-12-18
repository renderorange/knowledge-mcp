package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/renderorange/knowledge-mcp/knowledge"
	"github.com/renderorange/knowledge-mcp/projects"
)

func TestWriteDefaultsToKnowledge(t *testing.T) {
	dir := t.TempDir()
	res, _, err := projects.Build(nil, []string{dir}, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{
		"project":  filepath.Base(dir),
		"category": "conventions",
		"summary":  "Fresh store",
		"detail":   "Written without a prior init.",
		"source":   "test",
	}
	result, err := WriteHandler(res, nil)(context.Background(), req)
	if err != nil {
		t.Fatalf("WriteHandler() error: %v", err)
	}
	if result.IsError {
		t.Fatalf("fresh write rejected: %s", extractTextContent(t, result))
	}
	if _, err := os.Stat(filepath.Join(dir, "knowledge", "conventions.yaml")); err != nil {
		t.Errorf("write did not create knowledge/conventions.yaml: %v", err)
	}
}

// newOrgYAMLFixture builds an org root whose store is <root>/knowledge with
// YAML category files, then resolves it as an org ref.
func newOrgYAMLFixture(t *testing.T) (*projects.Resolver, string, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "knowledge")
	if err := knowledge.EnsureDir(dir); err != nil {
		t.Fatalf("EnsureDir() error: %v", err)
	}
	if err := knowledge.Save(knowledge.CategoryFilePath(dir, "conventions"),
		&knowledge.KnowledgeFile{Project: filepath.Base(root), Version: 1}); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	res, _, err := projects.Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}
	return res, filepath.Base(root), dir
}

func TestInitCreatesKnowledgeDir(t *testing.T) {
	dir := t.TempDir()
	res, _, err := projects.Build(nil, []string{dir}, "")
	if err != nil {
		t.Fatalf("projects.Build() error: %v", err)
	}

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{"project_path": dir}
	result, err := InitHandler(res)(context.Background(), req)
	if err != nil {
		t.Fatalf("InitHandler() error: %v", err)
	}
	if result.IsError {
		t.Fatalf("InitHandler() error result: %s", extractTextContent(t, result))
	}

	for _, cat := range knowledge.ValidCategories() {
		path := knowledge.CategoryFilePath(filepath.Join(dir, "knowledge"), cat)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("init did not create %s: %v", path, err)
		}
	}
}

func TestOrgWriteYAMLWithCategory(t *testing.T) {
	res, org, dir := newOrgYAMLFixture(t)

	idx := newIndexReady(t)
	defer idx.Close()
	idx.IndexAll(res)

	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]interface{}{
		"project":  org,
		"category": "conventions",
		"summary":  "Never flash firmware from a browser",
		"detail":   "Use a native or wine-hosted vendor tool instead.",
		"rule":     "NEVER flash firmware from a browser",
		"source":   "test",
	}
	result, err := WriteHandler(res, idx)(context.Background(), req)
	if err != nil {
		t.Fatalf("WriteHandler() error: %v", err)
	}
	if result.IsError {
		t.Fatalf("org YAML write rejected: %s", extractTextContent(t, result))
	}

	data, err := os.ReadFile(knowledge.CategoryFilePath(dir, "conventions"))
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	for _, want := range []string{"Never flash firmware from a browser", "NEVER flash firmware from a browser"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("org YAML missing %q: %s", want, data)
		}
	}

	listReq := mcp.CallToolRequest{}
	listReq.Params.Arguments = map[string]interface{}{"project": org}
	listResult, err := ListHandler(res, idx)(context.Background(), listReq)
	if err != nil {
		t.Fatalf("ListHandler() error: %v", err)
	}
	listContent := extractTextContent(t, listResult)
	var orgListed struct {
		Constraints []entryRef `json:"constraints"`
	}
	if err := json.Unmarshal([]byte(listContent), &orgListed); err != nil {
		t.Fatalf("list_knowledge did not return parseable JSON: %v\n%s", err, listContent)
	}
	var orgRule bool
	for _, c := range orgListed.Constraints {
		if c.ID == "conv-001" && strings.Contains(c.Rule, "NEVER flash firmware from a browser") {
			orgRule = true
		}
	}
	if !orgRule {
		t.Errorf("org rule not surfaced as a constraint: %s", listContent)
	}

	queryReq := mcp.CallToolRequest{}
	queryReq.Params.Arguments = map[string]interface{}{
		"project":  org,
		"query":    "native vendor tool",
		"category": "conventions",
	}
	queryResult, err := QueryHandler(res, idx)(context.Background(), queryReq)
	if err != nil {
		t.Fatalf("QueryHandler() error: %v", err)
	}
	queryContent := extractTextContent(t, queryResult)
	if !strings.Contains(queryContent, "Never flash firmware from a browser") {
		t.Errorf("org YAML query did not find the entry: %s", queryContent)
	}
}
