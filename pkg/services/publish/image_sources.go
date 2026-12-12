package publish

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/asset"
	"github.com/alswl/mind-forge/pkg/services/content"
)

func appendImageSources(ctx context.Context, body, project, artifact string, config *model.MindConfig, selected *model.Output) (string, error) {
	origin, err := filepath.Rel(project, artifact)
	if err != nil {
		return "", err
	}
	targets := markdown.LocalImageTargets(body, filepath.ToSlash(origin))
	if len(targets) == 0 {
		return body, nil
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return "", err
	}
	assetRoot := filepath.ToSlash(layout.Assets)
	roleRoot := assetRoot
	if selected != nil {
		roleRoot = path.Join("assets", selected.Mind)
	}
	indexPath, err := content.CheckedPath(project, "mind-index.yaml")
	if err != nil {
		return "", err
	}
	document, err := store.ReadIndex(indexPath, false)
	if err != nil {
		return "", err
	}
	if document.Value.Assets == nil {
		return body, nil
	}
	items := *document.Value.Assets
	indexed := make(map[string][]model.Asset, len(items))
	for _, item := range items {
		indexed[item.Path] = append(indexed[item.Path], item)
	}
	seen := make(map[string]bool)
	var entries []string
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if seen[target] || strings.Contains(target, "\\") || !strings.HasPrefix(target, assetRoot+"/") ||
			!strings.HasPrefix(target, roleRoot+"/") || len(indexed[target]) == 0 {
			continue
		}
		seen[target] = true
		file, err := content.CheckedPath(project, target)
		if err != nil {
			continue
		}
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		matches := indexed[target]
		if len(matches) != 1 {
			return "", output.Usage("multiple Asset entries match an image reference", "resolve duplicate Asset paths before including image sources")
		}
		if item := matches[0]; item.Kind == "image" {
			if entry := imageSourceEntry(item); entry != "" {
				entries = append(entries, entry)
			}
		}
	}
	if len(entries) == 0 {
		return body, nil
	}
	eol := "\n"
	if strings.Contains(body, "\r\n") {
		eol = "\r\n"
	}
	separator := eol + eol
	if strings.HasSuffix(body, eol+eol) {
		separator = ""
	} else if strings.HasSuffix(body, eol) {
		separator = eol
	}
	return body + separator + "## Image sources" + eol + eol + strings.Join(entries, eol) + eol, nil
}

func imageSourceEntry(item model.Asset) string {
	label := path.Base(item.Path)
	if !asset.ValidDescription(label) {
		return ""
	}
	label = escapeMarkdownText(label)
	sourceURL, description := "", ""
	if item.SourceURL != nil && asset.ValidSourceURL(*item.SourceURL) {
		sourceURL = strings.NewReplacer("&", "&amp;", "<", "%3C", ">", "%3E", "\\", "%5C").Replace(*item.SourceURL)
		label = "[" + label + "](<" + sourceURL + ">)"
	}
	if item.Description != nil && asset.ValidDescription(*item.Description) {
		description = escapeMarkdownText(strings.TrimSpace(*item.Description))
	}
	if sourceURL == "" && description == "" {
		return ""
	}
	if description != "" {
		label += " — " + description
	}
	return "- " + label
}

func escapeMarkdownText(value string) string {
	var result strings.Builder
	for _, char := range value {
		if strings.ContainsRune("\\`*_{}[]()<>#+-.!|~&:$^\"'=%?/@;", char) {
			result.WriteByte('\\')
		}
		result.WriteRune(char)
	}
	return result.String()
}
