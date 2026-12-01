package projects

import (
	"os"
	"path/filepath"
	"testing"
)

// The store lives in <owner>/knowledge. Legacy .agents/ is a fallback only.
func TestAgentsDirPrefersKnowledge(t *testing.T) {
	dir := mkdir(t, t.TempDir(), "proj")
	mkdir(t, dir, "knowledge")

	res, _, err := Build(nil, []string{dir}, "")
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}
	ref, err := res.Resolve("proj")
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if want := filepath.Join(dir, "knowledge"); res.AgentsDir(ref) != want {
		t.Errorf("AgentsDir = %q, want %q", res.AgentsDir(ref), want)
	}
	if want := filepath.Join(dir, "knowledge"); res.OrgKnowledgeDir(ref) != want {
		t.Errorf("OrgKnowledgeDir = %q, want %q", res.OrgKnowledgeDir(ref), want)
	}
}

func TestAgentsDirFallsBackToLegacyAgents(t *testing.T) {
	dir := mkdir(t, t.TempDir(), "legacy")
	mkdir(t, dir, ".agents")

	res, _, err := Build(nil, []string{dir}, "")
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}
	ref, err := res.Resolve("legacy")
	if err != nil {
		t.Fatalf("Resolve() error: %v", err)
	}

	if want := filepath.Join(dir, ".agents"); res.AgentsDir(ref) != want {
		t.Errorf("AgentsDir = %q, want legacy %q", res.AgentsDir(ref), want)
	}
}

// The repo that physically holds the org store must not also be listed as a
// project; otherwise its entries are double-indexed under two addresses.
func TestOrgStoreRepoNotAProject(t *testing.T) {
	root := t.TempDir()
	repo := mkdir(t, root, "store-repo")
	mkdir(t, repo, "knowledge")
	if err := os.Symlink(filepath.Join(repo, "knowledge"), filepath.Join(root, "knowledge")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	res, _, err := Build([]string{root}, nil, "")
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}

	org, err := res.Resolve(filepath.Base(root))
	if err != nil {
		t.Fatalf("org root did not resolve: %v", err)
	}
	if org.Kind != KindOrg {
		t.Errorf("Kind = %v, want KindOrg", org.Kind)
	}
	for _, name := range res.KnownNames() {
		if name == "store-repo" {
			t.Error("the org store repo was listed as a project")
		}
	}
}
