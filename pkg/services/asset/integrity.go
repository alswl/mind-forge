package asset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type Location struct {
	Article string `json:"article"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

type missingReference struct {
	Location
	Target string `json:"target"`
}

type hashMismatch struct {
	Path         string `json:"path"`
	RecordedHash string `json:"recorded_hash"`
	CurrentHash  string `json:"current_hash"`
}

type IntegrityReport struct {
	MissingReferences []missingReference `json:"missing_references"`
	UnusedAssets      []string           `json:"unused_assets"`
	HashMismatches    []hashMismatch     `json:"hash_mismatches"`
	MissingFiles      []string           `json:"missing_files"`
	UnregisteredFiles []string           `json:"unregistered_files"`
}

func articleFiles(ctx context.Context, project string, index model.Index) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config, err := app.LoadProjectConfig(project, project)
	if err != nil {
		return nil, err
	}
	if config == nil {
		defaults := model.DefaultMindConfig()
		config = &defaults
	}
	scanned, err := content.ScanArticleDocsStrict(ctx, project, config)
	if err != nil {
		return nil, err
	}
	candidates := map[string]bool{}
	for _, article := range scanned {
		if article.ArticlePath != nil {
			candidates[*article.ArticlePath] = true
		} else if article.ArticleDir != nil {
			candidates[path.Join(*article.ArticleDir, article.Filename+".md")] = true
		}
	}
	if index.Articles != nil {
		for _, article := range *index.Articles {
			if article.Path != "" {
				candidates[article.Path] = true
			}
		}
	}
	files := map[string]bool{}
	for name := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, err := projectRelative(project, name)
		if err != nil {
			return nil, err
		}
		full := joinPath(project, name)
		info, err := os.Stat(full)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if info.Mode().IsRegular() && path.Ext(name) == ".md" {
				files[filepath.ToSlash(name)] = true
			}
			continue
		}
		entries, err := os.ReadDir(full)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if entry.Type().IsRegular() && filepath.Ext(entry.Name()) == ".md" {
				files[path.Join(name, entry.Name())] = true
			}
		}
	}
	result := make([]string, 0, len(files))
	for name := range files {
		result = append(result, name)
	}
	slices.Sort(result)
	return result, nil
}

type destination struct {
	start, end int
	target     string
	image      bool
}

func articleDestinations(ctx context.Context, source, article string) ([]destination, error) {
	body, spans, err := markdown.LinkDestinationsContext(ctx, source, false)
	if err != nil {
		return nil, err
	}
	prefix := len(source) - len(body)
	result := make([]destination, 0, len(spans))
	for start, span := range spans {
		result = append(result, destination{prefix + start, prefix + start + len(span.Raw), markdown.RelativeLinkTarget(span.Raw, article), span.Image})
	}
	slices.SortFunc(result, func(a, b destination) int { return a.start - b.start })
	return result, ctx.Err()
}

func locationAt(source, article string, offset int) Location {
	prefix := source[:offset]
	start := strings.LastIndexByte(prefix, '\n') + 1
	return Location{Article: article, Line: 1 + strings.Count(prefix, "\n"), Column: 1 + utf8.RuneCountInString(prefix[start:])}
}

func Check(ctx context.Context, project string) (IntegrityReport, error) {
	report := IntegrityReport{[]missingReference{}, []string{}, []hashMismatch{}, []string{}, []string{}}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	canonical, err := filepath.EvalSymlinks(project)
	if err != nil {
		return report, err
	}
	project, err = filepath.Abs(canonical)
	if err != nil {
		return report, err
	}
	layout, err := projectLayout(project)
	if err != nil {
		return report, err
	}
	document, err := store.ReadIndexContext(ctx, joinPath(project, indexName), false)
	if err != nil {
		return report, err
	}
	items := assetEntries(document.Value)
	slices.SortStableFunc(items, func(a, b model.Asset) int { return strings.Compare(a.Path, b.Path) })
	indexed := make(map[string]bool, len(items))
	for _, item := range items {
		indexed[path.Clean(item.Path)] = true
	}
	articles, err := articleFiles(ctx, project, document.Value)
	if err != nil {
		return report, err
	}
	referenced := map[string]bool{}
	for _, article := range articles {
		raw, err := store.ReadFileContext(ctx, joinPath(project, article))
		if err != nil {
			return report, err
		}
		source := string(raw)
		destinations, err := articleDestinations(ctx, source, article)
		if err != nil {
			return report, err
		}
		for _, link := range destinations {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			target := link.target
			if target == "" || target == ".." || strings.HasPrefix(target, "../") || (!link.image && !indexed[target] && !strings.HasPrefix(target, path.Clean(layout.Assets)+"/")) {
				continue
			}
			referenced[target] = true
			full := joinPath(project, target)
			if _, err := store.CanonicalWithin(project, full); err != nil {
				return report, err
			}
			info, err := os.Stat(full)
			switch {
			case errors.Is(err, os.ErrNotExist), err == nil && !info.Mode().IsRegular():
				report.MissingReferences = append(report.MissingReferences, missingReference{locationAt(source, article, link.start), target})
			case err != nil:
				return report, err
			}
		}
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		name := path.Clean(item.Path)
		full := joinPath(project, name)
		if _, err := store.CanonicalWithin(project, full); err != nil {
			return report, err
		}
		info, err := os.Stat(full)
		if errors.Is(err, os.ErrNotExist) {
			report.MissingFiles = append(report.MissingFiles, name)
			continue
		}
		if err != nil {
			return report, err
		}
		if !info.Mode().IsRegular() {
			return report, fmt.Errorf("registered asset is not a regular file: %s", name)
		}
		if !referenced[name] {
			report.UnusedAssets = append(report.UnusedAssets, name)
		}
		if item.Hash != "" {
			hash, err := store.FileSHA256(ctx, full)
			if err != nil {
				return report, err
			}
			if !strings.EqualFold(hash, item.Hash) {
				report.HashMismatches = append(report.HashMismatches, hashMismatch{name, item.Hash, hash})
			}
		}
	}
	files, err := scan(ctx, project, joinPath(project, layout.Assets), true)
	if err != nil {
		return report, err
	}
	for _, name := range files {
		if !indexed[name] {
			report.UnregisteredFiles = append(report.UnregisteredFiles, name)
		}
	}
	return report, ctx.Err()
}
