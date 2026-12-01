package content

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

// MarkdownSource holds authored Markdown and its project-relative path.
type MarkdownSource struct {
	Path    string
	Content string
}

// ReadOutputSources reads an editable Output in the standard assembly order.
func ReadOutputSources(ctx context.Context, project string, item model.Output) ([]MarkdownSource, error) {
	path, err := CheckedPath(project, item.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	files, err := store.MarkdownSourceFiles(ctx, path, info.IsDir())
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Markdown sources in %s", item.Path)
	}
	sources := make([]MarkdownSource, 0, len(files))
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		body, err := readAuthoredMarkdown(file, "output")
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(project, file)
		if err != nil {
			return nil, err
		}
		sources = append(sources, MarkdownSource{Path: filepath.ToSlash(rel), Content: body})
	}
	return sources, nil
}
