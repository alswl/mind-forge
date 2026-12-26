package content

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type ArticleUpdateOptions struct {
	Title, Status *string
	DryRun        bool
	Now           time.Time
}
type ArticleUpdateReport struct {
	Article model.Article  `json:"article"`
	DryRun  bool           `json:"dry_run"`
	Changes map[string]any `json:"changes"`
}

func UpdateArticle(project, selector string, options ArticleUpdateOptions) (ArticleUpdateReport, error) {
	report := ArticleUpdateReport{DryRun: options.DryRun, Changes: map[string]any{}}
	if err := validateArticleStatus(options.Status); err != nil {
		return report, err
	}
	if options.Title == nil && options.Status == nil {
		return report, output.Usage("nothing to update: use --status and/or --title", "pass --status <STATUS> or --title \"New Title\"")
	}
	indexPath := filepath.Join(project, "mind-index.yaml")
	document, err := store.ReadIndex(indexPath, false)
	if err != nil {
		return report, err
	}
	config, err := app.LoadProjectConfig(project, project)
	if err != nil {
		return report, err
	}
	var discovered *[]model.Article
	if config != nil {
		view, _, err := discoverArticlesFromIndex(context.Background(), project, config, time.Time{}, document)
		if err != nil {
			return report, err
		}
		discovered = view.Articles
	}
	selected, err := selectArticleForShowOrUpdate(project, selector, document.Value.Articles, discovered)
	if err != nil {
		return report, err
	}
	if selected.indexPosition < 0 {
		hint := "run `mf article index` to register the article"
		return report, &output.Error{Kind: "not_found", Message: "article is not indexed: " + selected.article.Path, Hint: &hint}
	}
	article := (*document.Value.Articles)[selected.indexPosition]
	if options.Status != nil {
		report.Changes["status"] = map[string]any{"from": article.Status, "to": *options.Status}
	}
	var title *string
	if options.Title != nil {
		value := strings.TrimSpace(*options.Title)
		if value == "" {
			return report, output.Usage("title must not be empty", "pass a non-empty title")
		}
		title = &value
		report.Changes["title"] = map[string]any{"from": article.Title, "to": value}
	}
	report.Article = article
	var promptPath string
	var promptBytes []byte
	if title != nil {
		promptPath, promptBytes, err = prepareArticlePromptTitle(project, article.Path, document.Value, discovered, *title)
		if err != nil {
			return report, err
		}
	}
	if options.DryRun {
		return report, nil
	}

	now := options.Now
	if now.IsZero() {
		now = time.Now()
	}
	timestamp := now.UTC().Format("2006-01-02T15:04:05Z")
	indexBytes, err := document.RenderArticleUpdate(selected.indexPosition, title, options.Status, timestamp)
	if err != nil {
		return report, err
	}
	var original []byte
	if promptBytes != nil {
		original, err = os.ReadFile(indexPath)
		if err != nil {
			return report, err
		}
	}
	writer := store.AtomicWriter{}
	committed, indexErr := writer.WriteCommitted(indexPath, indexBytes, 0o644)
	if !committed {
		return report, indexErr
	}
	if promptBytes != nil {
		committed, err := writer.WriteCommitted(promptPath, promptBytes, 0o644)
		if err != nil {
			if !committed {
				err = errors.Join(err, writer.Write(indexPath, original, 0o644))
			}
			return report, errors.Join(indexErr, err)
		}
	}
	if title != nil {
		report.Article.Title = *title
	}
	if options.Status != nil {
		report.Article.Status = *options.Status
	}
	report.Article.UpdatedAt = timestamp
	return report, indexErr
}

func prepareArticlePromptTitle(project, articlePath string, index model.Index, discovered *[]model.Article, title string) (string, []byte, error) {
	target := model.NormalizeArticlePath(articlePath)
	stem := ArticleOutputStem(target)
	relative := "prompts/" + stem + ".md"
	path, err := CheckedPath(project, relative)
	if err != nil {
		return "", nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && !utf8.Valid(raw) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	text := string(raw)
	front, _, eol, complete := markdown.InitialFrontMatter(text)
	if !complete {
		return "", nil, nil
	}
	header, parsed := parseRoleHeader(front)
	if !parsed || header.title == nil {
		return "", nil, nil
	}
	binding := roleString(header.article)
	// Only an absent binding can safely fall back to the filename.
	if binding == "" && header.article != nil {
		return "", nil, nil
	}
	if binding != "" && model.NormalizeArticlePath(binding) != target {
		return "", nil, nil
	}
	if index.Prompts != nil {
		for _, prompt := range *index.Prompts {
			if model.NormalizeArticlePath(prompt.Path) == relative && prompt.Article != "" {
				if model.NormalizeArticlePath(prompt.Article) != target {
					return "", nil, nil
				}
				binding = prompt.Article
			}
		}
	}
	if binding == "" {
		for _, articles := range []*[]model.Article{index.Articles, discovered} {
			if articles == nil {
				continue
			}
			for _, article := range *articles {
				other := model.NormalizeArticlePath(article.Path)
				if other != target && ArticleOutputStem(other) == stem {
					return "", nil, nil
				}
			}
		}
	}
	updated, ok := replaceRoleScalar(front, header.title, title, false)
	check, valid := parseRoleHeader(updated)
	if !ok || !valid || roleString(check.title) != title {
		return "", nil, output.Usage("cannot safely update prompt title in "+relative, "use a plain or quoted title in the front matter")
	}
	if front == updated {
		return "", nil, nil
	}
	start := len("---") + len(eol)
	return path, []byte(text[:start] + updated + text[start+len(front):]), nil
}
