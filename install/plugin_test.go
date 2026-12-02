package install

import (
	"strings"
	"testing"
)

func TestRenderPluginContent(t *testing.T) {
	ts := string(RenderPlugin("/usr/local/bin/knowledge-mcp"))
	for _, want := range []string{
		"// knowledge-mcp:start", "// knowledge-mcp:end",
		"'hook-augment'", "/usr/local/bin/knowledge-mcp",
		"ctx.tool.hook('execute.after'", "KNM_LOG_LEVEL",
		"export default Plugin.define({", "id: 'knowledge-mcp'",
	} {
		if !strings.Contains(ts, want) {
			t.Errorf("plugin missing %q", want)
		}
	}
}

func TestRenderPluginIncludesSessionHook(t *testing.T) {
	src := string(RenderPlugin("/bin/k"))
	for _, want := range []string{
		"session.created",
		"ctx.tool.list()",
		"hasKnm",
		"!hasKnm",
		"console.warn",
		"knowledge-mcp",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("plugin missing %q", want)
		}
	}
}

// The generated plugin must not carry the V1 entrypoint shape, which V2
// refuses to load with "Plugin must export a default definition".
func TestRenderPluginHasNoV1Entrypoint(t *testing.T) {
	src := string(RenderPlugin("/bin/k"))
	for _, unwanted := range []string{
		"export const KnowledgeMcp",
		"client.app.agents()",
		"showToast",
		"tool.execute.after",
	} {
		if strings.Contains(src, unwanted) {
			t.Errorf("plugin still carries V1 shape %q", unwanted)
		}
	}
}
