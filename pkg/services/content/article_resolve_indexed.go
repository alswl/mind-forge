package content

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

// ResolveIndexedArticle follows the build/publish identity precedence. Display
// titles are deliberately absent: they need not be unique or stable.
func ResolveIndexedArticle(project, selector string) (model.Article, error) {
	index, err := store.ReadIndex(filepath.Join(project, "mind-index.yaml"), true)
	if err != nil {
		return model.Article{}, err
	}
	var articles []model.Article
	if index.Value.Articles != nil {
		articles = *index.Value.Articles
	}
	return ResolveIndexedEntries(articles, selector)
}

// ResolveIndexedEntries also serves read-only previews of a refreshed projection.
func ResolveIndexedEntries(articles []model.Article, selector string) (model.Article, error) {
	return ResolveIndexedEntriesWithUniqueOwner(articles, selector, nil)
}

var ErrAmbiguousImageOwner = errors.New("ambiguous indexed owner for article images")

func ambiguousImageOwner() error {
	failure := output.Usage(ErrAmbiguousImageOwner.Error(), "use the canonical indexed path")
	failure.Cause = ErrAmbiguousImageOwner
	return failure
}

// ResolveIndexedEntriesWithUniqueOwner preserves legacy precedence but refuses
// ties in a matching tier when one of the candidates needs a stable owner.
func ResolveIndexedEntriesWithUniqueOwner(articles []model.Article, selector string, needsOwner func(model.Article) bool) (model.Article, error) {
	notFound := func(message, hint string) (model.Article, error) {
		return model.Article{}, &output.Error{Kind: "not_found", Message: message, Hint: &hint}
	}
	if len(articles) == 0 {
		return notFound(fmt.Sprintf("no articles indexed; article '%s' not found", selector), "run `mf article index` to index articles")
	}
	predicates := []func(model.Article) bool{
		func(a model.Article) bool {
			return strings.TrimRight(strings.TrimSuffix(a.Path, ".md"), "/") == selector
		},
		func(a model.Article) bool { return a.Path == selector },
		func(a model.Article) bool { return ArticleOutputStem(a.Path) == selector },
		func(a model.Article) bool {
			return a.TemplateOrigin != nil && a.TemplateOrigin.TemplateName+"/"+a.TemplateOrigin.SlotValue == selector
		},
	}
	for _, match := range predicates {
		var matches []model.Article
		for _, article := range articles {
			if !match(article) {
				continue
			}
			if needsOwner == nil {
				return article, nil
			}
			matches = append(matches, article)
		}
		if len(matches) > 0 {
			if len(matches) > 1 {
				for _, article := range matches {
					if needsOwner(article) {
						return model.Article{}, ambiguousImageOwner()
					}
				}
			}
			return matches[0], nil
		}
	}
	var matches []model.Article
	for _, article := range articles {
		_, rest, ok := strings.Cut(article.Path, "/")
		if article.Path == "docs/"+selector || article.Path == "docs/"+selector+".md" || ok && strings.TrimSuffix(rest, ".md") == selector {
			matches = append(matches, article)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		if needsOwner != nil {
			for _, article := range matches {
				if needsOwner(article) {
					return model.Article{}, ambiguousImageOwner()
				}
			}
		}
		return model.Article{}, output.Usage(fmt.Sprintf("ambiguous article '%s'; found %d matches", selector, len(matches)), "use the canonical article key from `mf article list`")
	}
	return notFound(fmt.Sprintf("article '%s' not found", selector), "run `mf article list` to see available articles")
}
