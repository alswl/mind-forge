package content

import (
	"path"
	"regexp"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"go.yaml.in/yaml/v3"
)

// Keep the YAML node for in-place rebinding and the key line for lint diagnostics.
type roleHeader struct {
	article *yaml.Node
	title   *yaml.Node
	line    int
	mode    *string
}

func parseRoleHeader(front string) (roleHeader, bool) {
	doc, err := store.ParseYAML([]byte(front))
	if err != nil {
		return roleHeader{}, false
	}
	if len(doc.Root.Content) == 0 || doc.Root.Content[0].Kind != yaml.MappingNode {
		return roleHeader{}, true
	}
	root := doc.Root.Content[0]
	// In block YAML the mapping starts at the left margin, but an explicit
	// key such as "? article" starts two columns after the question mark.
	if root.Style&yaml.FlowStyle == 0 && root.Column != 1 {
		return roleHeader{}, true
	}
	var header roleHeader
	var merged, duplicate bool
	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		line := key.Line + 1
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}
		if key.Tag == "!!merge" {
			merged = true
		}
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			continue
		}
		if value.Kind == yaml.AliasNode {
			value = value.Alias
		}
		switch key.Value {
		case "article":
			duplicate = duplicate || header.article != nil
			header.article, header.line = value, line
		case "title":
			duplicate = duplicate || header.title != nil
			header.title = value
		case "mode":
			header.mode = promptMode(roleString(value))
		}
	}
	// Keep legacy reads tolerant. Do not synchronize a title when two keys
	// compete or when an opaque merge could supply the missing binding.
	if duplicate || merged && header.article == nil {
		header.title = nil
	}
	return header, true
}

func roleString(field *yaml.Node) string {
	if field == nil || field.Tag != "!!str" {
		return ""
	}
	return strings.TrimSpace(field.Value)
}

func promptMode(value string) *string {
	value = strings.TrimSpace(value)
	switch value {
	case "editorial", "research", "decision-research":
		return &value
	}
	return nil
}

func readRoleHeader(body string) (roleHeader, bool) {
	front, _, _, complete := markdown.InitialFrontMatter(body)
	if !complete {
		return roleHeader{}, false
	}
	return parseRoleHeader(front)
}

func roleArticleDeclaration(body string) (target string, line int, parsed bool) {
	header, parsed := readRoleHeader(body)
	return roleString(header.article), header.line, parsed
}

func ParsePromptFrontMatter(content string) (string, *string) {
	return ParseRoleFrontMatter(content)
}

func ParseRoleFrontMatter(content string) (string, *string) {
	if header, ok := readRoleHeader(content); ok {
		return roleString(header.article), header.mode
	}
	// Keep accepting incomplete or malformed headers in legacy projects.
	return legacyRoleFrontMatter(content)
}

func legacyRoleFrontMatter(content string) (string, *string) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return "", nil
	}
	article := ""
	var mode *string
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if rest, ok := strings.CutPrefix(line, "article:"); ok {
			value := strings.Trim(strings.TrimSpace(rest), "\"'")
			if value != "" {
				article = value
			}
		} else if rest, ok := strings.CutPrefix(line, "mode:"); ok {
			value := strings.Trim(strings.TrimSpace(rest), "\"'")
			mode = promptMode(value)
		}
	}
	return article, mode
}

// A Thinking file without an explicit target can use its own filename stem.
// Never choose between multiple articles sharing that stem.
type thinkingTargets map[string]string

func thinkingTargetsFor(index model.Index) thinkingTargets {
	targets := thinkingTargets{}
	if index.Articles != nil {
		for _, article := range *index.Articles {
			key := ArticleOutputStem(article.Path)
			if other, exists := targets[key]; exists && other != article.Path {
				targets[key] = ""
			} else {
				targets[key] = article.Path
			}
		}
	}
	return targets
}

func (targets thinkingTargets) binding(name, body string) string {
	declared, line, parsed := roleArticleDeclaration(body)
	if !parsed {
		declared, _ = legacyRoleFrontMatter(body)
	}
	stem := strings.TrimSuffix(path.Base(name), ".md")
	if declared == stem || declared == "" && line == 0 {
		if target := targets[stem]; target != "" {
			return target
		}
	}
	return declared
}

var quotedRoleScalar = regexp.MustCompile(`^('([^']|'')*'|"([^"\\]|\\.)*")`)

// Replace the parsed scalar in its original source. Re-encoding the full
// front matter would change unrelated formatting and comments.
func replaceRoleScalar(front string, field *yaml.Node, newValue string, canonical bool) (string, bool) {
	if field.Kind != yaml.ScalarNode || field.Anchor != "" {
		return "", false
	}
	lines := strings.SplitAfter(front, "\n")
	line := field.Line - 1
	if line < 0 || line >= len(lines) {
		return "", false
	}
	runes := []rune(lines[line])
	if field.Column < 1 || field.Column > len(runes) {
		return "", false
	}
	prefix := string(runes[:field.Column-1])
	raw := lines[line][len(prefix):]
	scalar := field.Value
	style := field.Style
	if style&yaml.TaggedStyle != 0 {
		end := strings.IndexAny(raw, " \t")
		if end < 0 {
			return "", false
		}
		tag := raw[:end]
		if tag != "!!str" && tag != "!<tag:yaml.org,2002:str>" {
			return "", false
		}
		value := strings.TrimLeft(raw[len(tag):], " \t")
		prefix += raw[:len(raw)-len(value)]
		raw = value
		style &^= yaml.TaggedStyle
	}
	var replacement string
	switch style {
	case yaml.SingleQuotedStyle, yaml.DoubleQuotedStyle:
		scalar = quotedRoleScalar.FindString(strings.TrimRight(raw, "\r\n"))
	case yaml.LiteralStyle, yaml.FoldedStyle:
		scalar = strings.TrimSpace(field.Value)
		line++
		for line < len(lines) && strings.TrimSpace(lines[line]) == "" {
			line++
		}
		if line >= len(lines) || strings.TrimSpace(lines[line]) != scalar {
			return "", false
		}
		raw = strings.TrimLeft(lines[line], " \t")
		prefix = lines[line][:len(lines[line])-len(raw)]
		replacement = newValue
	case 0:
	default:
		return "", false
	}
	if scalar == "" && field.Tag == "!!null" && strings.HasSuffix(prefix, ":") {
		prefix += " "
	} else if scalar == "" || !strings.HasPrefix(raw, scalar) {
		return "", false
	}
	if replacement == "" {
		// Filename lint has historically normalized prompt targets to plain scalars.
		if canonical {
			style = 0
		}
		if strings.ContainsAny(newValue, "\n\r") {
			style = yaml.DoubleQuotedStyle
		}
		encoded, err := yaml.Marshal(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: style, Value: newValue})
		if err != nil {
			return "", false
		}
		replacement = strings.TrimSuffix(string(encoded), "\n")
	}
	lines[line] = prefix + replacement + raw[len(scalar):]
	updated := strings.Join(lines, "")
	return updated, true
}
