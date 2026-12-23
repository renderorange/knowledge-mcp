package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const (
	mcpMarkerStart  = "// knowledge-mcp:start"
	mcpMarkerEnd    = "// knowledge-mcp:end"
	permMarkerStart = "// knowledge-mcp:permission:start"
	permMarkerEnd   = "// knowledge-mcp:permission:end"
)

var errHandWrittenEntry = errors.New("hand-written knowledge-mcp entry without knowledge-mcp markers")

// MergeMCPEntry adds (or refreshes) the knowledge-mcp MCP entry in opencode
// config text, preserving jsonc comments and unrelated keys. The entry is
// written in the native V2 shape (mcp.servers.knowledge-mcp) with a fixed cwd
// and pooling enabled so OpenCode shares one server across Locations.
func MergeMCPEntry(existing []byte, binPath string, flags []string, cwd string) ([]byte, bool, error) {
	content := string(existing)
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		entry, _ := renderEntry(binPath, flags, cwd, "      ")
		out := "{\n  \"$schema\": \"https://opencode.ai/config.json\",\n  \"mcp\": {\n    \"servers\": {\n" + entry + "\n    }\n  },\n}\n"
		return []byte(out), true, nil
	}
	if err := sanityCheck(content); err != nil {
		return nil, false, err
	}

	hasMarkers := strings.Contains(content, mcpMarkerStart) && strings.Contains(content, mcpMarkerEnd)
	if hasMarkers {
		if inside, located := markersInsideServers(content); located && inside {
			return replaceMarkedRegion(content, binPath, flags, cwd)
		}
		// Legacy marked entry (or otherwise misplaced markers): strip it and
		// re-insert under mcp.servers.
		content = stripBlock(content, mcpMarkerStart, mcpMarkerEnd)
		if err := sanityCheck(content); err != nil {
			return nil, false, err
		}
	}

	if handWritten(content) {
		return nil, false, errHandWrittenEntry
	}

	out, err := insertNativeEntry(content, binPath, flags, cwd)
	if err != nil {
		return nil, false, err
	}
	if err := sanityCheck(out); err != nil {
		return nil, false, err
	}
	return []byte(out), true, nil
}

func insertNativeEntry(content, binPath string, flags []string, cwd string) (string, error) {
	open, close, ok := findMCPObject(content)
	if !ok {
		// No mcp key: append a native mcp.servers block before the final closing brace.
		idx := strings.LastIndex(content, "}")
		if idx < 0 {
			return "", errors.New("no closing brace found and no mcp key; cannot merge")
		}
		base := topIndent(content)
		serversIndent := base + "  "
		entry, _ := renderEntry(binPath, flags, cwd, serversIndent+"  ")
		before := strings.TrimSpace(content[:idx])
		pfx := ""
		if before != "" && !strings.HasSuffix(before, ",") && !strings.HasSuffix(before, "{") {
			pfx = ","
		}
		block := base + "\"mcp\": {\n" + serversIndent + "\"servers\": {\n" + entry + "\n" + serversIndent + "}\n" + base + "},\n"
		return strings.TrimRight(content[:idx], " \t\n") + pfx + "\n" + block + content[idx:], nil
	}

	if _, sOpen, _, hasServers := findDirectObjectKey(content, open, "servers"); hasServers {
		serversIndent := lineIndentAt(content, sOpen)
		entry, _ := renderEntry(binPath, flags, cwd, serversIndent+"  ")
		return insertAfterBrace(content, sOpen, entry), nil
	}

	mcpIndent := lineIndentAt(content, open)
	serversIndent := mcpIndent + "  "
	entry, _ := renderEntry(binPath, flags, cwd, serversIndent+"  ")
	block := serversIndent + "\"servers\": {\n" + entry + "\n" + serversIndent + "}"
	if hasObjectEntries(content, open, close) {
		block += ","
	}
	return insertAfterBrace(content, open, block), nil
}

func markersInsideServers(content string) (inside bool, located bool) {
	open, _, ok := findMCPObject(content)
	if !ok {
		return false, false
	}
	_, sOpen, sClose, ok := findDirectObjectKey(content, open, "servers")
	if !ok {
		return false, false
	}
	markerPos := strings.Index(content, mcpMarkerStart)
	return markerPos > sOpen && markerPos < sClose, true
}

func findMCPObject(content string) (int, int, bool) {
	re := regexp.MustCompile(`(^|\n)([ \t]*)"mcp"[ \t]*:[ \t]*\{`)
	loc := re.FindStringSubmatchIndex(content)
	if loc == nil {
		return 0, 0, false
	}
	open := loc[1] - 1
	close := matchingDelimiter(content, open, '{', '}')
	if close < 0 {
		return 0, 0, false
	}
	return open, close, true
}

// findDirectObjectKey locates a direct child key of the object whose opening
// brace is at open (its matching brace must be at/known from open). It returns
// the key's position and the value object's brace span.
func findDirectObjectKey(content string, open int, want string) (keyPos, objOpen, objClose int, ok bool) {
	close := matchingDelimiter(content, open, '{', '}')
	if close < 0 {
		return 0, 0, 0, false
	}
	i := open + 1
	for {
		i = skipJSONCWhitespace(content, i)
		if i >= close {
			return 0, 0, 0, false
		}
		if content[i] == ',' {
			i++
			continue
		}
		if content[i] != '"' {
			return 0, 0, 0, false
		}
		keyStart := i
		keyEnd := parseJSONStringEnd(content, i)
		if keyEnd < 0 {
			return 0, 0, 0, false
		}
		raw := content[keyStart:keyEnd]
		key, uerr := strconv.Unquote(raw)
		if uerr != nil {
			key = strings.Trim(raw, "\"")
		}
		j := skipJSONCWhitespace(content, keyEnd)
		if j >= close || content[j] != ':' {
			return 0, 0, 0, false
		}
		j = skipJSONCWhitespace(content, j+1)
		if key == want && j < close && content[j] == '{' {
			objClose := matchingDelimiter(content, j, '{', '}')
			if objClose < 0 || objClose > close {
				return 0, 0, 0, false
			}
			return keyStart, j, objClose, true
		}
		j = skipJSONValue(content, j)
		if j < 0 || j > close {
			return 0, 0, 0, false
		}
		i = j
	}
}

func skipJSONCWhitespace(s string, i int) int {
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				i += 2
				for i < len(s) && s[i] != '\n' {
					i++
				}
				continue
			}
			if s[i+1] == '*' {
				i += 2
				for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
					i++
				}
				if i+1 < len(s) {
					i += 2
				}
				continue
			}
		}
		break
	}
	return i
}

func skipJSONValue(s string, i int) int {
	i = skipJSONCWhitespace(s, i)
	if i >= len(s) {
		return -1
	}
	switch s[i] {
	case '"':
		return parseJSONStringEnd(s, i)
	case '{':
		c := matchingDelimiter(s, i, '{', '}')
		if c < 0 {
			return -1
		}
		return c + 1
	case '[':
		c := matchingDelimiter(s, i, '[', ']')
		if c < 0 {
			return -1
		}
		return c + 1
	default:
		for i < len(s) {
			c := s[i]
			if c == ',' || c == '}' || c == ']' || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
				break
			}
			i++
		}
		return i
	}
}

func parseJSONStringEnd(s string, start int) int {
	esc := false
	for i := start + 1; i < len(s); i++ {
		if esc {
			esc = false
			continue
		}
		if s[i] == '\\' {
			esc = true
			continue
		}
		if s[i] == '"' {
			return i + 1
		}
	}
	return -1
}

func matchingDelimiter(s string, open int, openCh, closeCh byte) int {
	depth := 0
	inStr := false
	esc := false
	for i := open; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			continue
		}
		if c == '/' && i+1 < len(s) {
			if s[i+1] == '/' {
				i += 2
				for i < len(s) && s[i] != '\n' {
					i++
				}
				continue
			}
			if s[i+1] == '*' {
				i += 2
				for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		if c == openCh {
			depth++
		} else if c == closeCh {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func lineIndentAt(s string, pos int) string {
	if pos > len(s) {
		pos = len(s)
	}
	start := strings.LastIndex(s[:pos], "\n") + 1
	i := start
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[start:i]
}

func insertAfterBrace(s string, bracePos int, block string) string {
	rest := s[bracePos+1:]
	if strings.HasPrefix(rest, "\n") || strings.HasPrefix(rest, "\r\n") {
		return s[:bracePos+1] + "\n" + block + rest
	}
	return s[:bracePos+1] + "\n" + block + "\n" + lineIndentAt(s, bracePos) + rest
}

func hasObjectEntries(content string, open, close int) bool {
	i := skipJSONCWhitespace(content, open+1)
	return i < close && content[i] != '}'
}

func topIndent(content string) string {
	re := regexp.MustCompile(`(?m)^([ \t]*)"[^"]+"[ \t]*:`)
	if m := re.FindStringSubmatch(content); m != nil {
		return m[1]
	}
	return "  "
}

// MergePermissionRule adds (or refreshes) the external_directory permission
// rule for the knowledge-mcp state directory.
func MergePermissionRule(existing []byte, stateDir, homeDir string) ([]byte, bool, error) {
	content := string(existing)
	rel := strings.TrimPrefix(stateDir, homeDir)
	rel = strings.TrimPrefix(rel, "/")
	tildePath := "~/" + rel + "/**"

	if strings.Contains(content, permMarkerStart) && strings.Contains(content, permMarkerEnd) {
		return replacePermMarkedRegion(content, tildePath)
	}

	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		entry := renderPermEntry(tildePath, "  ")
		out := "{\n  \"$schema\": \"https://opencode.ai/config.json\",\n  \"permission\": {\n" + entry + "  },\n}\n"
		return []byte(out), true, nil
	}

	indent := detectIndent(content)
	entry := renderPermEntry(tildePath, indent)

	permRE := regexp.MustCompile(`(^|\n)([ \t]*)"permission"[ \t]*:[ \t]*\{`)
	if loc := permRE.FindStringSubmatchIndex(content); loc != nil {
		insertAt := loc[1]
		out := content[:insertAt] + "\n" + entry + content[insertAt:]
		if err := sanityCheck(out); err != nil {
			return nil, false, err
		}
		return []byte(out), true, nil
	}

	idx := strings.LastIndex(content, "}")
	if idx < 0 {
		return nil, false, errors.New("no closing brace found and no permission key; cannot merge")
	}
	before := strings.TrimSpace(content[:idx])
	pfx := ""
	if !strings.HasSuffix(before, ",") && !strings.HasSuffix(before, "{") {
		pfx = ","
	}
	out := strings.TrimRight(content[:idx], " \t\n") + pfx + "\n" + indent + "\"permission\": {\n" + entry + indent + "},\n" + content[idx:]
	if err := sanityCheck(out); err != nil {
		return nil, false, err
	}
	return []byte(out), true, nil
}

func replacePermMarkedRegion(content, tildePath string) ([]byte, bool, error) {
	startIdx := strings.Index(content, permMarkerStart)
	endIdx := strings.Index(content, permMarkerEnd)

	markedRegion := content[startIdx : endIdx+len(permMarkerEnd)]
	if strings.Contains(markedRegion, tildePath) {
		return []byte(content), false, nil
	}

	after := content[endIdx:]
	newline := strings.Index(after, "\n")
	replaceEnd := len(content)
	if newline >= 0 {
		replaceEnd = endIdx + newline + 1
	}

	lineStart := strings.LastIndex(content[:startIdx], "\n") + 1
	indent := content[lineStart:startIdx]

	entry := renderPermEntry(tildePath, indent)
	out := content[:lineStart] + entry + content[replaceEnd:]
	if err := sanityCheck(out); err != nil {
		return nil, false, err
	}
	return []byte(out), true, nil
}

func renderPermEntry(tildePath, space string) string {
	inner := space + "  "
	return strings.Join([]string{
		space + permMarkerStart,
		space + "\"external_directory\": {",
		inner + "\"" + tildePath + "\": \"allow\"",
		space + "},",
		space + permMarkerEnd + "\n",
	}, "\n")
}

func mustHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		panic("resolve home: " + err.Error())
	}
	return home
}

func replaceMarkedRegion(content, binPath string, flags []string, cwd string) ([]byte, bool, error) {
	startIdx := strings.Index(content, mcpMarkerStart)
	endIdx := strings.Index(content, mcpMarkerEnd)
	after := content[endIdx:]
	newline := strings.Index(after, "\n")
	replaceEnd := len(content)
	if newline >= 0 {
		replaceEnd = endIdx + newline + 1
	}

	lineStart := strings.LastIndex(content[:startIdx], "\n") + 1
	indent := content[lineStart:startIdx]

	entry, _ := renderEntry(binPath, flags, cwd, indent)
	out := content[:lineStart] + entry + "\n" + content[replaceEnd:]
	if err := sanityCheck(out); err != nil {
		return nil, false, err
	}
	return []byte(out), true, nil
}

func handWritten(content string) bool {
	return regexp.MustCompile(`(?m)^[ \t]*"knowledge-mcp"[ \t]*:`).MatchString(content)
}

// renderEntry returns the marker-delimited entry block, indented with
// `space`, plus the indent string itself.
func renderEntry(binPath string, flags []string, cwd, space string) (string, string) {
	cmd := append([]string{binPath}, flags...)
	var parts []string
	for _, c := range cmd {
		b, _ := json.Marshal(c)
		parts = append(parts, string(b))
	}
	cmdJSON := "[" + strings.Join(parts, ", ") + "]"
	cwdJSON, _ := json.Marshal(cwd)
	inner := space + "  "
	lines := []string{
		space + mcpMarkerStart,
		space + "\"knowledge-mcp\": {",
		inner + "\"command\": " + string(cmdJSON) + ",",
		inner + "\"type\": \"local\",",
		inner + "\"cwd\": " + string(cwdJSON) + ",",
		inner + "\"pool\": true",
		space + "},",
		space + mcpMarkerEnd,
	}
	return strings.Join(lines, "\n"), space
}

func detectIndent(content string) string {
	if m := regexp.MustCompile(`(?m)^([ \t]*)"mcp"`).FindStringSubmatch(content); m != nil {
		return m[1] + "  "
	}
	if m := regexp.MustCompile(`(?m)^([ \t]*)"[^"]+"[ \t]*:`).FindStringSubmatch(content); m != nil {
		return m[1]
	}
	return "  "
}

// sanityCheck rejects edits that would produce unbalanced braces outside
// strings — a proxy for "jsonc still plausibly parses".
func sanityCheck(content string) error {
	inStr, esc := false, false
	depth := 0
	for _, r := range content {
		switch {
		case inStr && esc:
			esc = false
		case inStr && r == '\\':
			esc = true
		case inStr && r == '"':
			inStr = false
		case !inStr && r == '"':
			inStr = true
		case !inStr && r == '{':
			depth++
		case !inStr && r == '}':
			depth--
		}
	}
	if depth != 0 {
		return fmt.Errorf("refusing edit: braces unbalanced (depth %d)", depth)
	}
	return nil
}
