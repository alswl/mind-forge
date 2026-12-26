package markdown

import (
	"fmt"
	"strings"
	"unicode"
)

// InitialFrontMatter returns only a complete opening YAML block.
func InitialFrontMatter(content string) (front, body, eol string, ok bool) {
	opening := 4
	eol = "\n"
	if strings.HasPrefix(content, "---\r\n") {
		opening, eol = 5, "\r\n"
	} else if !strings.HasPrefix(content, "---\n") {
		return "", content, "", false
	}
	remaining := content[opening:]
	for offset := 0; offset < len(remaining); {
		next := len(remaining)
		if end := strings.IndexByte(remaining[offset:], '\n'); end >= 0 {
			next = offset + end + 1
		}
		if strings.TrimRight(remaining[offset:next], "\r\n") == "---" {
			return remaining[:offset], remaining[next:], eol, true
		}
		offset = next
	}
	return "", content, "", false
}

const visibilityKey = "mind-forge-visibility"

func BlockVisibility(content string) (string, error) {
	fields, err := ParseFrontMatter(content)
	if err != nil {
		// Legacy articles may use delimiters around non-YAML text.
		front, _, _, _ := InitialFrontMatter(content)
		if !strings.Contains(front, visibilityKey) {
			return "public", nil
		}
		return "", err
	}
	return FrontMatterVisibility(content, fields)
}

// FrontMatterVisibility uses the same decoded fields as the authoring view.
func FrontMatterVisibility(content string, fields map[string]any) (string, error) {
	if len(fields) == 0 {
		return "public", nil
	}
	value, present := fields[visibilityKey]
	if value == "private" {
		return "private", nil
	}
	if present && value != "public" {
		return "", fmt.Errorf("invalid mind-forge-visibility value '%v': expected 'public' or 'private'", value)
	}

	// A line interpreted as private by older builds must not silently become
	// public when YAML treats it as nested data or part of a multiline value.
	front, _, _, _ := InitialFrontMatter(content)
	for line := range strings.SplitSeq(front, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), visibilityKey+":")
		if !ok {
			continue
		}
		// YAML treats leading non-ASCII spaces as part of a top-level key.
		key, _, _ := strings.Cut(line, ":")
		if !present && fields[key] == "private" {
			return "private", nil
		}
		if strings.Trim(strings.TrimSpace(rest), "\"'") == "private" {
			return "", fmt.Errorf("ambiguous mind-forge-visibility: declare visibility at the top level")
		}
		break
	}
	return "public", nil
}
