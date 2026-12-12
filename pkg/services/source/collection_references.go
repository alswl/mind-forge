package source

import (
	"context"
	"path"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
	"github.com/alswl/mind-forge/pkg/services/content"
)

func collectionReferences(ctx context.Context, project string, item model.Source, articles *[]model.Article) ([]model.Reference, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if item.Path == nil {
		return nil, nil
	}
	targets := map[string]bool{*item.Path: true}
	for _, entry := range item.Collection.Entries {
		if entry.Snapshot != nil {
			targets[path.Join(path.Dir(*item.Path), entry.Snapshot.File)] = true
		}
	}
	var refs []model.Reference
	seen := map[string]bool{}
	check := func(kind, identity string, view model.Output) error {
		files, err := content.ReadOutputSources(ctx, project, view)
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !seen[file.Path] && lifecycle.HasInboundMarkdownLink(file.Content, file.Path, targets) {
				seen[file.Path] = true
				refs = append(refs, model.Reference{FromKind: kind, FromID: identity, FromPath: &file.Path, Kind: "markdown"})
			}
		}
		return nil
	}
	config, err := content.ConfigFor(project)
	if err != nil {
		return nil, err
	}
	if config.ContentLayout != nil {
		minds, err := content.DiscoverContext(ctx, project, project)
		if err != nil {
			return nil, err
		}
		for _, mind := range minds {
			for _, view := range mind.Outputs {
				if err := check("output", view.Identity, view); err != nil {
					return nil, err
				}
			}
		}
	}
	if articles != nil {
		for _, article := range *articles {
			if err := check("article", article.Title, model.Output{Path: article.Path}); err != nil {
				return nil, err
			}
		}
	}
	return refs, nil
}

func refuseCollectionReferences(name string, refs []model.Reference) error {
	if len(refs) == 0 {
		return nil
	}
	paths := make([]string, 0, len(refs))
	for _, ref := range refs {
		paths = append(paths, *ref.FromPath)
	}
	return output.Usage("source '"+name+"' is referenced by: "+strings.Join(paths, ", "), "update the referring files before changing the collection path, or keep the files when removing the registration")
}
