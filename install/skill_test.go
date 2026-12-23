package install

import (
	"strings"
	"testing"

	"github.com/renderorange/knowledge-mcp/tools"
)

func TestRenderSkillMDContent(t *testing.T) {
	md := string(RenderSkillMD(tools.Registry))
	for _, want := range []string{
		"---\n", "name: knowledge-mcp", "description:",
		"list_knowledge", "query_knowledge", "write_knowledge",
		"## Gotchas", "summaries are not rules",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("skill missing %q", want)
		}
	}
	for _, spec := range tools.Registry {
		if !strings.Contains(md, spec.Name) {
			t.Errorf("skill missing tool %q", spec.Name)
		}
	}
}

func TestRenderSkillMDCodeModeCallForm(t *testing.T) {
	md := string(RenderSkillMD(tools.Registry))
	for _, want := range []string{
		`tools["knowledge-mcp"].query_knowledge`,
		`project:`,
		`"_global"`,
		`tools["knowledge-mcp"].list_projects()`,
		`search({ namespace: "knowledge-mcp" })`,
	} {
		if !strings.Contains(md, want) {
			t.Errorf("skill missing Code Mode call-form detail %q", want)
		}
	}
}

// The org store uses the same knowledge/<category>.yaml layout as projects
// (GH-48/GH-50). The skill must not send agents at the removed markdown API.
func TestRenderSkillMDOrgStoreWording(t *testing.T) {
	md := string(RenderSkillMD(tools.Registry))
	for _, stale := range []string{"file=<name>.md", "markdown SECTIONS", "summary is the section heading"} {
		if strings.Contains(md, stale) {
			t.Errorf("skill still describes the removed org markdown store: %q", stale)
		}
	}
	if !strings.Contains(md, "<org>/knowledge/<category>.yaml") {
		t.Errorf("skill does not say where org entries are written")
	}
}
