package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/renderorange/knowledge-mcp/knowledge"
	"github.com/renderorange/knowledge-mcp/projects"
	"github.com/renderorange/knowledge-mcp/search"
)

// entryRef is the JSON shape of one knowledge entry. The field names match
// query_knowledge's results, so a caller can handle the output of both without
// a second decoder.
type entryRef struct {
	ID       string `json:"id"`
	Summary  string `json:"summary"`
	Detail   string `json:"detail"`
	Rule     string `json:"rule,omitempty"`
	Category string `json:"category"`
	Project  string `json:"project"`
	Date     string `json:"date"`
}

type knowledgeList struct {
	Constraints []entryRef `json:"constraints"`
	Entries     []entryRef `json:"entries"`
	// Failures travels inside the payload rather than ahead of it: a warning
	// prepended to JSON makes the whole response unparseable, and a caller that
	// dropped to a string search would lose the warning entirely.
	Failures []search.LoadFailure `json:"failures,omitempty"`
	// Empty distinguishes "the store holds nothing" from "the file could not be
	// read". A caller must not conclude the rule does not exist when a load
	// failed.
	Empty bool `json:"empty,omitempty"`
}

func (l *knowledgeList) marshal() (string, error) {
	if l.Constraints == nil {
		l.Constraints = []entryRef{}
	}
	if l.Entries == nil {
		l.Entries = []entryRef{}
	}
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ListHandler handles the list_knowledge MCP tool.
func ListHandler(res *projects.Resolver, idx *search.Index) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := request.RequireString("project")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		ref, resolveErr := res.Resolve(project)
		if resolveErr != nil {
			return mcp.NewToolResultError(resolveErr.Error()), nil
		}

		filterCategory := request.GetString("category", "")
		if filterCategory != "" && !knowledge.IsValidCategory(filterCategory) {
			return mcp.NewToolResultError(fmt.Sprintf(
				"invalid category: %q (must be %s)", filterCategory, strings.Join(knowledge.ValidCategories(), ", "))), nil
		}

		list := knowledgeList{Constraints: []entryRef{}, Entries: []entryRef{}}

		// For non-global lookups, include the shared global store. Each entry
		// carries its own project so a merged list is never mistaken for the
		// project's own.
		if ref.Address != projects.GlobalAddress {
			if globalRef, ok := res.GlobalRef(); ok {
				gc, ge, gFailures := collectEntries(res.AgentsDir(globalRef), projects.GlobalAddress, filterCategory)
				list.Constraints = append(list.Constraints, gc...)
				list.Entries = append(list.Entries, ge...)
				list.Failures = append(list.Failures, gFailures...)
			}
		}

		lc, le, localFailures := collectEntries(res.AgentsDir(ref), project, filterCategory)
		list.Constraints = append(list.Constraints, lc...)
		list.Entries = append(list.Entries, le...)
		list.Failures = append(list.Failures, localFailures...)

		// An empty result from a store that partly failed to load is not an
		// empty store, and saying so is the point of the failures field.
		if len(list.Constraints) == 0 && len(list.Entries) == 0 && len(list.Failures) == 0 {
			list.Empty = true
		}

		text, err := list.marshal()
		if err != nil {
			return mcp.NewToolResultError("failed to encode knowledge list: " + err.Error()), nil
		}
		return mcp.NewToolResultText(text), nil
	}
}

// collectEntries reads every category for one store, splitting rules
// (constraints) from everything else.
func collectEntries(agentsDir, projectName, filterCategory string) ([]entryRef, []entryRef, []search.LoadFailure) {
	constraints := []entryRef{}
	entries := []entryRef{}
	var failures []search.LoadFailure

	for _, cat := range knowledge.ValidCategories() {
		if filterCategory != "" && cat != filterCategory {
			continue
		}

		catPath := knowledge.CategoryFilePath(agentsDir, cat)

		mu := fileLocks.Get(catPath)
		mu.RLock()
		kf, loadErr := knowledge.LoadOrCreate(catPath, projectName)
		mu.RUnlock()

		if loadErr != nil {
			// A category that cannot be parsed is a missing rule, not an
			// absent one. Record it so the response can say the list is short.
			failures = append(failures, search.LoadFailure{
				Project: projectName,
				Path:    catPath,
				Err:     loadErr.Error(),
			})
			continue
		}

		for _, entry := range kf.Entries {
			ref := entryRef{
				ID:       entry.ID,
				Summary:  entry.Summary,
				Detail:   entry.Detail,
				Rule:     entry.Rule,
				Category: cat,
				Project:  projectName,
				Date:     entry.Date,
			}
			if entry.Rule != "" {
				constraints = append(constraints, ref)
			} else {
				entries = append(entries, ref)
			}
		}
	}

	return constraints, entries, failures
}
