package content

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	"go.yaml.in/yaml/v3"
)

func (inventory *contentInventory) rebindArticleRoles(project, oldPath, newPath string, index model.Index, moved map[string]string) error {
	if oldPath == newPath {
		return nil
	}
	registered := map[string]bool{}
	for _, article := range *index.Articles {
		registered[model.NormalizeArticlePath(article.Path)] = true
	}
	for _, role := range []string{"prompts", "thinking"} {
		directory, err := inventory.projectPath(project, role)
		if err != nil {
			return err
		}
		for name, entry := range inventory.after {
			if entry.Kind != "file" || path.Dir(name) != directory || strings.HasPrefix(path.Base(name), ".") ||
				path.Ext(name) != ".md" || !utf8.Valid(entry.Bytes) {
				continue
			}
			original := name
			if from, ok := moved[name]; ok {
				original = from
			}
			text := string(entry.Bytes)
			front, _, eol, complete := markdown.InitialFrontMatter(text)
			if !complete {
				continue
			}
			field, line, _ := roleArticleField(front)
			if field == nil || field.Tag != "!!str" {
				continue
			}
			target := strings.TrimSpace(field.Value)
			if role == "thinking" && target != "" && target == strings.TrimSuffix(path.Base(original), ".md") {
				target = driftThinkingTarget(registered, original, "", target, line, false)
			}
			if model.NormalizeArticlePath(target) != model.NormalizeArticlePath(oldPath) {
				continue
			}
			updated, ok := replaceRoleArticleValue(front, field, newPath)
			if !ok {
				return outcome.Usage("cannot safely update article declaration in "+original, "use a plain or quoted article path in the front matter")
			}
			start := len("---") + len(eol)
			entry.Bytes = []byte(text[:start] + updated + text[start+len(front):])
			inventory.after[name] = entry
		}
	}
	return nil
}

var quotedArticleScalar = regexp.MustCompile(`^('([^']|'')*'|"([^"\\]|\\.)*")`)

// Replace the parsed scalar in its original source. Re-encoding the full
// front matter would change unrelated formatting and comments.
func replaceRoleArticleValue(front string, field *yaml.Node, newPath string) (string, bool) {
	if field.Anchor != "" {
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
		scalar = quotedArticleScalar.FindString(strings.TrimRight(raw, "\r\n"))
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
		replacement = newPath
	case 0:
	default:
		return "", false
	}
	if scalar == "" || !strings.HasPrefix(raw, scalar) {
		return "", false
	}
	if replacement == "" {
		encoded, err := yaml.Marshal(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: style, Value: newPath})
		if err != nil {
			return "", false
		}
		replacement = strings.TrimSuffix(string(encoded), "\n")
	}
	lines[line] = prefix + replacement + raw[len(scalar):]
	updated := strings.Join(lines, "")
	check, _, _ := roleArticleField(updated)
	return updated, check != nil && check.Tag == "!!str" && strings.TrimSpace(check.Value) == newPath
}
