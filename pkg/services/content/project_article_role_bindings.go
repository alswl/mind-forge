package content

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"go.yaml.in/yaml/v3"
)

func articleRoleFiles(root, project string, config *model.MindConfig, bundle bool) (map[string][]string, error) {
	files := map[string][]string{}
	if !bundle {
		for _, role := range []struct{ kind, directory string }{{"prompt", "prompts"}, {"thinking", "thinking"}} {
			paths, err := roleMarkdownPaths(project, role.directory)
			if err != nil {
				return nil, err
			}
			files[role.kind] = paths
		}
		return files, nil
	}
	excluded, err := mindDiscoveryExclusions(root, project, config)
	if err != nil {
		return nil, err
	}
	entries, err := children(project, "", excluded)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.directory || ValidateMindName(config, entry.name) != nil {
			continue
		}
		for _, kind := range []string{"prompt", "thinking"} {
			relative := entry.name + "/" + kind + ".md"
			path, err := CheckedPath(project, relative)
			if err != nil {
				return nil, err
			}
			info, err := os.Stat(path)
			if err == nil && info.Mode().IsRegular() {
				files[kind] = append(files[kind], relative)
			} else if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	return files, nil
}

func checkArticleRoleBindings(ctx context.Context, root, project string, config *model.MindConfig, index model.Index,
	registered, missing map[string]bool, add func(kind, path, origin, message string, line int)) error {
	bundle := config.ContentLayout != nil && *config.ContentLayout == "bundle"
	files, err := articleRoleFiles(root, project, config, bundle)
	if err != nil {
		return err
	}
	prompts := make(map[string][]string)
	for _, entry := range files["prompt"] {
		prompts[entry] = nil
	}
	thinking := make(map[string][]string)
	for _, entry := range files["thinking"] {
		thinking[entry] = nil
	}
	if index.Prompts != nil {
		for _, entry := range *index.Prompts {
			path := model.NormalizeArticlePath(entry.Path)
			prompts[path] = append(prompts[path], model.NormalizeArticlePath(entry.Article))
		}
	}
	if index.Thinking != nil {
		for _, entry := range *index.Thinking {
			path := model.NormalizeArticlePath(entry.Path)
			thinking[path] = append(thinking[path], model.NormalizeArticlePath(entry.Article))
		}
	}

	for _, role := range []struct {
		kind    string
		targets map[string][]string
	}{{"prompt", prompts}, {"thinking", thinking}} {
		for path, indexed := range role.targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			full, info, err := driftStat(project, path)
			if err != nil {
				return err
			}
			kind := role.kind
			checkTarget := func(value, origin string, line int) {
				if value == "" {
					if kind == "prompt" {
						add("invalid_prompt_target", path, origin, "prompt has no article binding target", line)
					}
				} else if !registered[value] || missing[value] {
					add("invalid_"+kind+"_target", path, origin, fmt.Sprintf("binding target %q is not an available registered article", value), line)
				}
			}
			if info == nil || !info.Mode().IsRegular() {
				if len(indexed) != 0 {
					for _, target := range indexed {
						checkTarget(target, driftIndex, 0)
					}
					add("missing_"+kind, path, driftIndex, "registered "+kind+" file is missing", 0)
				}
				continue
			}
			raw, err := os.ReadFile(full)
			if err != nil {
				return err
			}
			body := string(raw)
			declared, line, parsed := roleArticleDeclaration(body)
			if len(indexed) == 0 {
				// An unindexed role can be independent. Only a complete
				// front matter header with a target declares a binding.
				if declared == "" {
					continue
				}
				actual := declared
				if kind == "thinking" {
					actual = driftThinkingTarget(registered, path, "", declared, line, bundle)
				}
				checkTarget(model.NormalizeArticlePath(actual), path, line)
				add("unregistered_"+kind+"_binding", path, path, "declared "+kind+" binding has no index registration", line)
				continue
			}
			if !parsed {
				declared, _ = ParsePromptFrontMatter(body)
				line = bindingLine(body)
			}
			for _, target := range indexed {
				actual := declared
				if kind == "thinking" {
					actual = driftThinkingTarget(registered, path, target, declared, line, bundle)
				}
				actual = model.NormalizeArticlePath(actual)
				if target == actual && declared != "" {
					checkTarget(actual, path, line)
					continue
				}
				checkTarget(target, driftIndex, 0)
				if target != actual {
					checkTarget(actual, path, line)
					add(kind+"_binding_mismatch", path, path, fmt.Sprintf("index binding %q differs from file binding %q", target, actual), line)
				}
			}
		}
	}
	return nil
}

func roleArticleDeclaration(body string) (target string, line int, parsed bool) {
	front, _, _, complete := markdown.InitialFrontMatter(body)
	if !complete {
		return "", 0, false
	}
	field, line, parsed := roleArticleField(front)
	if field == nil || field.Tag != "!!str" {
		return "", line, parsed
	}
	return strings.TrimSpace(field.Value), line, parsed
}

func roleArticleField(front string) (field *yaml.Node, line int, parsed bool) {
	document, err := store.ParseYAML([]byte(front))
	if err != nil {
		return nil, 0, false
	}
	if len(document.Root.Content) == 0 || document.Root.Content[0].Kind != yaml.MappingNode {
		return nil, 0, true
	}
	fields := document.Root.Content[0].Content
	for i := 0; i+1 < len(fields); i += 2 {
		key, value := fields[i], fields[i+1]
		if key.Value == "article" && (value.Tag == "!!str" || value.Tag == "!!null") {
			field, line = value, key.Line+1
		}
	}
	return field, line, true
}

// Legacy Thinking projections use the ledger stem. Bundle ledgers belong to
// their containing mind and may serve several articles.
func driftThinkingTarget(registered map[string]bool, path, indexed, declared string, line int, bundle bool) string {
	stem := strings.TrimSuffix(filepath.Base(path), ".md")
	prefix := ""
	if bundle && filepath.Base(path) == "thinking.md" {
		directory := filepath.Dir(path)
		stem = filepath.Base(directory)
		prefix = filepath.ToSlash(directory) + "/"
	}
	if line > 0 && declared != stem {
		return declared
	}
	inBundle := func(article string) bool { return prefix != "" && strings.HasPrefix(article, prefix) }
	if registered[indexed] && inBundle(indexed) {
		return indexed
	}
	match := ""
	for article := range registered {
		key := ArticleOutputStem(article)
		if inBundle(article) || key == stem || indexed == article && filepath.Base(key) == stem {
			if match != "" {
				return declared
			}
			match = article
		}
	}
	if match == "" {
		return declared
	}
	return match
}

func bindingLine(body string) int {
	lines := strings.Split(body, "\n")
	if strings.TrimSuffix(lines[0], "\r") != "---" {
		return 0
	}
	line := 0
	for i, text := range lines[1:] {
		if strings.TrimSpace(text) == "---" {
			break
		}
		if strings.HasPrefix(text, "article:") {
			line = i + 2
		}
	}
	return line
}
