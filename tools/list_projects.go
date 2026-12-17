package tools

import (
	"context"
	"encoding/json"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/renderorange/knowledge-mcp/projects"
)

// projectRef is the JSON shape of one project or org root.
type projectRef struct {
	Name      string `json:"name"`
	Qualifier string `json:"qualifier,omitempty"`
	Path      string `json:"path"`
	Address   string `json:"address"`
	Kind      string `json:"kind"`
	// Ambiguous is true when the bare name is not a usable address, so the
	// caller must use Address (qualifier/name). Reported as a field because a
	// marker appended to a display line is only visible to a human reader.
	Ambiguous bool `json:"ambiguous"`
}

type projectList struct {
	Projects []projectRef `json:"projects"`
	OrgRoots []projectRef `json:"org_roots"`
}

// ListProjectsHandler handles the list_projects MCP tool.
//
// The response is JSON. The tool's job is to hand back a set, so its value is
// data, not a report: a caller filtering by path must not have to parse a
// display format, and treating prose as a list yields an empty result instead
// of an error.
func ListProjectsHandler(res *projects.Resolver) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		list := projectList{
			Projects: []projectRef{},
			OrgRoots: []projectRef{},
		}

		for _, ref := range res.Snapshot() {
			if ref.Kind == projects.KindOrg {
				list.OrgRoots = append(list.OrgRoots, projectRef{
					Name:    ref.Name,
					Path:    ref.Path,
					Address: ref.Address,
					Kind:    "org",
				})
				continue
			}
			list.Projects = append(list.Projects, projectRef{
				Name:      ref.Name,
				Qualifier: ref.Qualifier,
				Path:      ref.Path,
				Address:   ref.Address,
				Kind:      "project",
				Ambiguous: ref.Address != ref.Name,
			})
		}

		data, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return mcp.NewToolResultError("failed to encode project list: " + err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	}
}
