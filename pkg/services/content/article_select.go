package content

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/common/textcase"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type articleSelection struct {
	article       model.Article
	indexPosition int
}

// Keep discovery available to both commands, including unindexed candidates
// that would make an otherwise writable selector ambiguous.
func selectArticleForShowOrUpdate(project, selector string, indexed, discovered *[]model.Article) (articleSelection, error) {
	if err := store.RejectTraversal(selector, "project"); err != nil {
		return articleSelection{}, err
	}
	if filepath.IsAbs(selector) {
		return articleSelection{}, output.Usage("article selectors use project-relative paths", "use an identity from `mf article list`")
	}

	var candidates []articleSelection
	positions := map[string]int{}
	if indexed != nil {
		for i, article := range *indexed {
			key := model.NormalizeArticlePath(article.Path)
			if _, exists := positions[key]; !exists {
				positions[key] = i
			}
			candidates = append(candidates, articleSelection{article: article, indexPosition: i})
		}
	}
	if discovered != nil {
		for _, article := range *discovered {
			if i, exists := positions[model.NormalizeArticlePath(article.Path)]; exists {
				candidates[i].article = article
			} else {
				candidates = append(candidates, articleSelection{article: article, indexPosition: -1})
			}
		}
	}

	path := model.NormalizeArticlePath(selector)
	var matches, partial []articleSelection
	for _, candidate := range candidates {
		article := candidate.article
		target := model.NormalizeArticlePath(article.Path)
		switch {
		case strings.HasSuffix(selector, "/"):
			if target != path || !isArticleDirectory(project, article.Path) {
				continue
			}
		case strings.HasSuffix(path, ".md"):
			if target != path || isArticleDirectory(project, article.Path) {
				continue
			}
		case strings.Contains(selector, "/"):
			if target != path && target != path+".md" {
				continue
			}
		default:
			if !textcase.ASCIIEqualFold(ArticleOutputStem(target), selector) &&
				!textcase.ASCIIEqualFold(filepath.Base(strings.TrimSuffix(target, ".md")), selector) &&
				!textcase.ASCIIEqualFold(article.Title, selector) {
				if selector != "" && strings.Contains(target, selector) {
					partial = append(partial, candidate)
				}
				continue
			}
		}
		matches = append(matches, candidate)
	}

	if len(matches) == 0 {
		matches = partial
	}
	switch len(matches) {
	case 0:
		return articleSelection{}, articleSelectorNotFound(selector)
	case 1:
		if _, err := store.CanonicalWithin(project, filepath.Join(project, matches[0].article.Path)); err != nil {
			return articleSelection{}, err
		}
		return matches[0], nil
	default:
		paths := make([]string, 0, len(matches))
		for _, match := range matches {
			path := match.article.Path
			if isArticleDirectory(project, path) && !strings.HasSuffix(path, "/") {
				path += "/"
			}
			paths = append(paths, path)
		}
		sort.Strings(paths)
		quoted := make([]string, len(paths))
		for i, path := range paths {
			quoted[i] = fmt.Sprintf("%q", path)
		}
		hint := "use the explicit .md file path or directory path ending in /"
		return articleSelection{}, &output.Error{Kind: "selection_ambiguous", Message: fmt.Sprintf("article %q is ambiguous: %s", selector, strings.Join(quoted, ", ")),
			Hint: &hint, Candidates: &paths}
	}
}

func isArticleDirectory(project, path string) bool {
	return strings.HasSuffix(path, "/") || !strings.HasSuffix(path, ".md") || isDirectory(filepath.Join(project, path))
}

func articleSelectorNotFound(selector string) *output.Error {
	hint := "use `mf article list --project <project>` to see available articles"
	return &output.Error{Kind: "not_found", Message: fmt.Sprintf("article '%s' not found", selector), Hint: &hint}
}
