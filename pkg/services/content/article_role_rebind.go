package content

import (
	"path"
	"strings"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
)

type roleRebindScope int

const (
	selectedRoleFiles roleRebindScope = iota
	lintPromptBindings
	allRoleBindings
)

func (inventory *contentInventory) rebindArticleRoles(project, oldPath, newPath string, index model.Index, selected map[string]string, scope roleRebindScope) error {
	if oldPath == newPath {
		return nil
	}
	targets := thinkingTargetsFor(index)
	for _, role := range []string{"prompts", "thinking"} {
		directory, err := inventory.projectPath(project, role)
		if err != nil {
			return err
		}
		for name, entry := range inventory.after {
			if entry.Kind != "file" || !strings.HasPrefix(name, directory+"/") || path.Ext(name) != ".md" {
				continue
			}
			original, included := selected[name]
			if !included {
				if scope == selectedRoleFiles || scope == lintPromptBindings && role != "prompts" ||
					path.Dir(name) != directory || strings.HasPrefix(path.Base(name), ".") {
					continue
				}
				original = name
			}
			if !utf8.Valid(entry.Bytes) {
				continue
			}
			text := string(entry.Bytes)
			front, _, eol, complete := markdown.InitialFrontMatter(text)
			if !complete {
				continue
			}
			header, _ := parseRoleHeader(front)
			field := header.article
			if field == nil || field.Tag != "!!str" {
				continue
			}
			target := strings.TrimSpace(field.Value)
			if role == "thinking" && target != "" && target == strings.TrimSuffix(path.Base(original), ".md") {
				target = targets[target]
			}
			if model.NormalizeArticlePath(target) != model.NormalizeArticlePath(oldPath) {
				continue
			}
			updated, ok := replaceRoleScalar(front, field, newPath, scope == lintPromptBindings && role == "prompts")
			check, valid := parseRoleHeader(updated)
			if !ok || !valid || roleString(check.article) != newPath {
				return outcome.Usage("cannot safely update article declaration in "+original, "use a plain or quoted article path in the front matter")
			}
			start := len("---") + len(eol)
			entry.Bytes = []byte(text[:start] + updated + text[start+len(front):])
			inventory.after[name] = entry
		}
	}
	return nil
}
