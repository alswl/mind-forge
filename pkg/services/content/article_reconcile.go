package content

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func ArticleDiff(index model.Index, scanned []model.ScannedArticle, docs string) model.ArticleDiff {
	_, diff := reconcileArticleEntries(index, scanned, docs, nil)
	return diff
}

func reconcileArticleEntries(index model.Index, scanned []model.ScannedArticle, docs string, supplemental []model.Article) ([]model.Article, model.ArticleDiff) {
	diff := model.ArticleDiff{Added: model.JSONArray[model.ScannedArticle]{}, Removed: model.JSONArray[model.Article]{}}
	paths := map[string]bool{}
	for _, entry := range scanned {
		paths[model.NormalizeArticlePath(scannedArticlePath(entry, docs))] = true
	}
	for _, article := range supplemental {
		paths[model.NormalizeArticlePath(article.Path)] = true
	}
	retained := []model.Article{}
	indexed := map[string]bool{}
	if index.Articles != nil {
		for _, article := range *index.Articles {
			key := model.NormalizeArticlePath(article.Path)
			if indexed[key] {
				continue
			}
			indexed[key] = true
			if paths[key] {
				retained = append(retained, article)
			} else {
				diff.Removed = append(diff.Removed, article)
			}
		}
	}
	for _, entry := range scanned {
		key := model.NormalizeArticlePath(scannedArticlePath(entry, docs))
		if !indexed[key] {
			diff.Added = append(diff.Added, entry)
			indexed[key] = true
		}
	}
	return retained, diff
}

func articleIndexSupplement(project string, config *model.MindConfig, docs, timestamp string) ([]model.Article, []string, error) {
	declared, err := declaredArticlePaths(project, config, docs)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]string, 0, len(declared))
	for id := range declared {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	articles := []model.Article{}
	warnings := []string{}
	for _, id := range ids {
		target := declared[id]
		if ArticleContentKind(project, target) == "missing" {
			warnings = append(warnings, "declared article identity '"+target+"' has no content on disk (configured as '"+id+"')")
		}
		articles = append(articles, freshArticle(project, target, strings.ReplaceAll(id, "-", " "), timestamp))
	}
	generated, err := ScanTemplateArticles(project, config)
	if err != nil {
		return nil, warnings, err
	}
	prefixes := []string{}
	for _, item := range config.Build.Articles {
		if item.ArticleDir != nil {
			prefixes = append(prefixes, strings.TrimRight(path.Clean(*item.ArticleDir), "/")+"/")
		}
	}
	for _, article := range generated {
		covered := false
		for _, prefix := range prefixes {
			if strings.HasPrefix(article.Path, prefix) {
				covered = true
				break
			}
		}
		if !covered {
			articles = append(articles, article)
		}
	}
	return articles, warnings, nil
}

func roleIndexDetails[T any](added, removed model.JSONArray[T], kept uint64) map[string]any {
	return map[string]any{"added": added, "removed": removed, "kept_count": kept, "scanned_count": uint64(len(added)) + kept}
}

type articleIndexPlan struct {
	articles []model.Article
	diff     model.ArticleDiff
	kept     int
}

// planArticleIndex checks storage compatibility before callers write index projections.
func planArticleIndex(project string, config *model.MindConfig, index model.Index, scanned []model.ScannedArticle, docs string, now time.Time) (articleIndexPlan, []string, error) {
	timestamp := articleTimestamp(now)
	supplemental, warnings, err := articleIndexSupplement(project, config, docs, timestamp)
	if err != nil {
		return articleIndexPlan{}, warnings, err
	}
	articles, diff := reconcileArticleEntries(index, scanned, docs, supplemental)
	kept := len(articles)
	covered := make(map[string]bool, kept+len(diff.Added))
	for _, article := range articles {
		covered[model.NormalizeArticlePath(article.Path)] = true
	}
	for _, item := range diff.Added {
		target := scannedArticlePath(item, docs)
		articles = append(articles, freshArticle(project, target, item.Title, timestamp))
		covered[model.NormalizeArticlePath(target)] = true
	}
	for _, article := range supplemental {
		key := model.NormalizeArticlePath(article.Path)
		if !covered[key] {
			articles = append(articles, article)
			covered[key] = true
			diff.Added = append(diff.Added, supplementalArticleView(article))
		}
	}
	if err := validateArticleIndexPaths(articles); err != nil {
		return articleIndexPlan{}, warnings, err
	}
	return articleIndexPlan{articles: articles, diff: diff, kept: kept}, warnings, nil
}

func validateArticleIndexPaths(articles []model.Article) error {
	paths := make(map[string]string, len(articles))
	for _, article := range articles {
		key := model.ArticleIndexKey(article.Path)
		if previous, exists := paths[key]; exists && model.NormalizeArticlePath(previous) != model.NormalizeArticlePath(article.Path) {
			return &output.Error{
				Kind:    "content_conflict",
				Message: fmt.Sprintf("article index key %q is shared by %q and %q", key, previous, article.Path),
			}
		}
		paths[key] = article.Path
	}
	return nil
}

func IndexArticles(project string, dryRun bool, now time.Time) (output.VerbResult, []string, error) {
	result := output.VerbResult{Verb: output.Index, Kind: "article", DryRun: dryRun}
	config, err := ConfigFor(project)
	if err != nil {
		return result, nil, err
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return result, nil, err
	}
	scanned, err := ScanArticleDocs(project, config)
	if err != nil {
		return result, nil, err
	}
	indexPath := filepath.Join(project, "mind-index.yaml")
	document, err := store.ReadIndex(indexPath, false)
	if err != nil {
		return result, nil, err
	}
	plan, warnings, err := planArticleIndex(project, config, document.Value, scanned, layout.Articles, now)
	if err != nil {
		return result, warnings, err
	}
	articles, diff, kept := plan.articles, plan.diff, plan.kept
	updated := document.Value
	if updated.Articles == nil || len(*updated.Articles) != kept || len(articles) != kept {
		sort.SliceStable(articles, func(i, j int) bool { return articles[i].Path < articles[j].Path })
		if updated.Articles != nil || len(articles) != 0 {
			updated.Articles = &articles
		}
	}

	prompt, err := reconcilePrompts(project, &updated, dryRun)
	if err != nil {
		return result, warnings, err
	}
	thinking, err := reconcileThinking(project, &updated, dryRun)
	if err != nil {
		return result, warnings, err
	}
	raw, rewritten, err := document.RenderWithSections(updated)
	if err != nil {
		return result, warnings, err
	}
	if !dryRun && len(rewritten) != 0 {
		if err := (store.AtomicWriter{}).Write(indexPath, raw, 0o644); err != nil {
			return result, warnings, err
		}
	}

	templatesCount := 0
	if config.Templates != nil {
		for _, template := range *config.Templates {
			if template.Mode == "generated" {
				templatesCount++
			}
		}
	}
	details := map[string]any{
		"kept_count": kept, "scanned_count": len(scanned), "templates_scanned": templatesCount,
		"rewritten_sections": rewritten,
		"prompts":            roleIndexDetails(prompt.Added, prompt.Removed, prompt.KeptCount),
		"thinking":           roleIndexDetails(thinking.Added, thinking.Removed, thinking.KeptCount),
	}
	if dryRun {
		addedJSON := make([]map[string]any, 0, len(diff.Added))
		for _, item := range diff.Added {
			entry := map[string]any{
				"title": item.Title, "filename": item.Filename,
				"identity": scannedArticlePath(item, layout.Articles),
				"path":     scannedArticlePath(item, layout.Articles),
			}
			if item.ArticleDir != nil {
				entry["article_dir"] = *item.ArticleDir
			}
			if item.ArticlePath != nil {
				entry["article_path"] = *item.ArticlePath
			}
			addedJSON = append(addedJSON, entry)
		}
		details["added"], details["removed"] = addedJSON, []model.Article(diff.Removed)
	} else {
		addedJSON := make([]map[string]any, 0, len(diff.Added))
		for _, item := range diff.Added {
			addedJSON = append(addedJSON, articleIndexEntry(scannedArticlePath(item, layout.Articles)))
		}
		removedJSON := make([]map[string]any, 0, len(diff.Removed))
		for _, item := range diff.Removed {
			removedJSON = append(removedJSON, articleIndexEntry(item.Path))
		}
		details["kept_count"] = len(articles)
		details["added"], details["removed"] = addedJSON, removedJSON
	}
	result.Details = details
	return result, warnings, nil
}

func supplementalArticleView(article model.Article) model.ScannedArticle {
	target := article.Path
	return model.ScannedArticle{
		Title: article.Title, Filename: strings.TrimSuffix(path.Base(target), ".md"), ArticlePath: &target,
	}
}

func articleIndexEntry(path string) map[string]any {
	return map[string]any{"identity": path, "path": path}
}
