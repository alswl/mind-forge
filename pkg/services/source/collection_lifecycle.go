package source

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
)

func collectionLocation(sources, name string) string {
	return filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, name, store.CollectionDescriptor))
}

func (service Service) renameCollection(ctx context.Context, project, cwd, target string, doc *store.IndexDocument, items []model.Source, pos int, force, dryRun bool) (RenameOutcome, error) {
	result := RenameOutcome{Before: items[pos], After: items[pos], DryRun: dryRun}
	layout, err := projectLayout(project)
	if err != nil {
		return result, err
	}
	if err := store.ValidateCollectionBundle(ctx, project, layout.Sources, items[pos]); err != nil {
		return result, err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	relative, err := relativePath(project, target)
	if err != nil {
		return result, err
	}
	name := filepath.Base(filepath.Dir(relative))
	if !collectionName.MatchString(name) || relative != collectionLocation(layout.Sources, name) {
		return result, output.Usage("choose a canonical collection descriptor path", "")
	}
	for i, item := range items {
		if i != pos && (item.Name == name || item.Path != nil && *item.Path == relative) {
			return result, NameCollisionError(name, nil)
		}
	}
	result.After.Name, result.After.Path = name, &relative
	if relative == *result.Before.Path {
		return result, nil
	}
	if !force {
		refs, err := collectionReferences(ctx, project, result.Before, doc.Value.Articles)
		if err != nil {
			return result, err
		}
		if err := refuseCollectionReferences(result.Before.Name, refs); err != nil {
			return result, err
		}
	}
	destination, err := store.CollectionPath(project, relative)
	if err != nil {
		return result, err
	}
	destination = filepath.Dir(destination)
	if err := absentCollectionDestination(destination); err != nil {
		return result, err
	}
	if dryRun {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	items[pos] = result.After
	updated := doc.Value
	updated.Sources = &items
	err = service.applyLocalCollection(ctx, project, layout.Sources, lifecycle.CollectionChange{Operation: "rename", Name: result.Before.Name, NewName: name, Tree: store.RegisteredCollectionTree(result.Before)}, doc, updated, nil)
	return result, err
}

func absentCollectionDestination(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return output.Usage("collection destination already exists", "")
}

func (service Service) moveCollection(ctx context.Context, project, target string, sourceDoc *store.IndexDocument, items []model.Source, pos int, dryRun bool) (MoveOutcome, error) {
	item := items[pos]
	result := MoveOutcome{Name: item.Name, DryRun: dryRun}
	sourceLayout, err := projectLayout(project)
	if err != nil {
		return result, err
	}
	if err := store.ValidateCollectionBundle(ctx, project, sourceLayout.Sources, item); err != nil {
		return result, err
	}
	refs, err := collectionReferences(ctx, project, item, sourceDoc.Value.Articles)
	if err != nil {
		return result, err
	}
	if err := refuseCollectionReferences(item.Name, refs); err != nil {
		return result, err
	}
	targetLayout, err := projectLayout(target)
	if err != nil {
		return result, err
	}
	return lifecycle.MoveCollection(ctx, project, target, sourceLayout.Sources, targetLayout.Sources, sourceDoc, items, pos, dryRun, service.saveCollection)
}

func (service Service) recoverCollectionMove(ctx context.Context, project, target, selector string, dryRun bool) (*MoveOutcome, error) {
	sl, err := projectLayout(project)
	if err != nil {
		return nil, err
	}
	tl, err := projectLayout(target)
	if err != nil {
		return nil, err
	}
	name := selector
	if strings.Contains(selector, "/") {
		name = filepath.Base(filepath.Dir(selector))
		if selector != collectionLocation(sl.Sources, name) {
			return nil, nil
		}
	}
	if !collectionName.MatchString(name) {
		return nil, nil
	}
	return lifecycle.RecoverCollectionMove(ctx, project, target, sl.Sources, tl.Sources, name, dryRun, service.saveCollection)
}
