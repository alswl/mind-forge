package content

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func LintArticleDriftRequest(ctx context.Context, root, cwd string, selector *string) ([]map[string]any, ProjectLintSummary, error) {
	project, err := app.ResolveProject(root, selector, cwd, false)
	var issues []model.ProjectLintIssue
	if err == nil {
		issues, err = lintArticleDrift(ctx, project)
	}
	if err != nil {
		var failure *outcome.Error
		if errors.As(err, &failure) {
			checkFailure := *failure
			checkFailure.Lifecycle = true
			return nil, ProjectLintSummary{}, &checkFailure
		}
		return nil, ProjectLintSummary{}, &outcome.Error{
			Kind: "article_drift_check_failed", Message: err.Error(), Cause: err, Lifecycle: true,
		}
	}
	objects := make([]map[string]any, 0, len(issues))
	for _, issue := range issues {
		object, err := outcome.Object(issue)
		if err != nil {
			return nil, ProjectLintSummary{}, err
		}
		objects = append(objects, object)
	}
	count := uint64(len(issues))
	return objects, ProjectLintSummary{Errors: count, Unfixed: count}, nil
}

const driftIndex = "mind-index.yaml"

func lintArticleDrift(ctx context.Context, project string) ([]model.ProjectLintIssue, error) {
	config, err := ConfigFor(project)
	if err != nil {
		return nil, err
	}
	layout, _ := app.ResolveEffectiveLayout(config)
	indexPath, err := store.CanonicalWithin(project, filepath.Join(project, driftIndex))
	if err != nil {
		return nil, err
	}
	document, err := store.ReadIndex(indexPath, false)
	if err != nil {
		return nil, err
	}
	index := document.Value
	scanned, err := scanArticleDocs(ctx, project, config)
	if err != nil {
		return nil, err
	}

	issues := []model.ProjectLintIssue{}
	add := func(kind, path, origin, message string, line int) {
		issues = append(issues, model.ProjectLintIssue{
			Kind: kind, Severity: "error", Path: path, Origin: origin, Line: line, Message: message,
		})
	}
	registered := map[string]bool{}
	missing := map[string]bool{}
	directories := map[string]bool{}
	origins := map[string]bool{}
	if index.Articles != nil {
		for _, article := range *index.Articles {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			path := model.NormalizeArticlePath(article.Path)
			full, info, err := driftStat(project, path)
			if err != nil {
				return nil, err
			}
			registered[path] = true
			switch {
			case info == nil || !(info.IsDir() || info.Mode().IsRegular()):
				missing[path] = true
				add("missing_article", path, driftIndex, "registered article is missing", 0)
			case info.IsDir():
				directories[path] = true
				blocks, err := finalArticleBlocks(full, path)
				if err != nil {
					return nil, err
				}
				for _, block := range blocks {
					origins[filepath.ToSlash(block)] = true
				}
			default:
				origins[path] = true
			}
		}
	}

	for _, article := range ArticleDiff(index, scanned, layout.Articles).Added {
		path := model.NormalizeArticlePath(scannedArticlePath(article, layout.Articles))
		if directories[filepath.ToSlash(filepath.Dir(path))] {
			continue
		}
		add("unregistered_article", path, "", "article exists without an index registration", 0)
		if strings.HasSuffix(path, ".md") {
			origins[path] = true
		} else {
			blocks, err := finalArticleBlocks(filepath.Join(project, path), path)
			if err != nil {
				return nil, err
			}
			for _, block := range blocks {
				origins[filepath.ToSlash(block)] = true
			}
		}
	}
	checkBinding := func(role, path, target string) error {
		path = model.NormalizeArticlePath(path)
		full, info, err := driftStat(project, path)
		if err != nil {
			return err
		}
		target = model.NormalizeArticlePath(target)
		checkTarget := func(value, origin string, line int) {
			if value == "" {
				if role == "prompt" {
					add("invalid_prompt_target", path, origin, "prompt has no article binding target", line)
				}
			} else if !registered[value] || missing[value] {
				add("invalid_"+role+"_target", path, origin, fmt.Sprintf("binding target %q is not an available registered article", value), line)
			}
		}
		checkTarget(target, driftIndex, 0)
		if info == nil || !info.Mode().IsRegular() {
			add("missing_"+role, path, driftIndex, "registered "+role+" file is missing", 0)
			return nil
		}
		body, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		actual, _ := ParsePromptFrontMatter(string(body))
		line := bindingLine(string(body))
		if role == "thinking" {
			bundle := config.ContentLayout != nil && *config.ContentLayout == "bundle"
			actual = driftThinkingTarget(registered, path, target, actual, line, bundle)
		}
		actual = model.NormalizeArticlePath(actual)
		if target != actual {
			checkTarget(actual, path, line)
			add(role+"_binding_mismatch", path, path, fmt.Sprintf("index binding %q differs from file binding %q", target, actual), line)
		}
		return nil
	}
	if index.Prompts != nil {
		for _, entry := range *index.Prompts {
			if err := checkBinding("prompt", entry.Path, entry.Article); err != nil {
				return nil, err
			}
		}
	}
	if index.Thinking != nil {
		for _, entry := range *index.Thinking {
			if err := checkBinding("thinking", entry.Path, entry.Article); err != nil {
				return nil, err
			}
		}
	}
	if len(missing) > 0 {
		for origin := range origins {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			full, info, err := driftStat(project, origin)
			if err != nil {
				return nil, err
			}
			if info == nil || !info.Mode().IsRegular() {
				continue
			}
			body, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			for _, link := range articleDriftLinks(string(body), origin) {
				if missing[link.path] {
					add("broken_article_link", link.path, origin, fmt.Sprintf("link points to missing registered article %q", link.path), link.line)
				}
			}
		}
	}
	slices.SortFunc(issues, func(a, b model.ProjectLintIssue) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Origin, b.Origin),
			cmp.Compare(a.Line, b.Line), cmp.Compare(a.Message, b.Message))
	})
	return issues, nil
}

func driftStat(project, relative string) (string, os.FileInfo, error) {
	if relative == "" || relative == "." || relative == ".." || filepath.IsAbs(relative) || strings.HasPrefix(relative, "../") {
		return "", nil, outcome.Usage("invalid project-relative index path: "+relative, "")
	}
	full, err := store.CanonicalWithin(project, filepath.Join(project, relative))
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(full)
	if errors.Is(err, os.ErrNotExist) {
		return full, nil, nil
	}
	return full, info, err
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
