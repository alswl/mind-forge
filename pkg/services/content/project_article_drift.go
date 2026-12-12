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
		issues, err = lintArticleDrift(ctx, root, project)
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

func lintArticleDrift(ctx context.Context, root, project string) ([]model.ProjectLintIssue, error) {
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
	if err := checkArticleRoleBindings(ctx, root, project, config, index, registered, missing, add); err != nil {
		return nil, err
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
