package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type RenameOutcome struct {
	Before, After model.Source
	DryRun        bool
}
type MoveOutcome = lifecycle.CollectionMoveOutcome

func (service Service) Rename(project, cwd, name, target string, force, dryRun bool) (RenameOutcome, error) {
	return service.RenameContext(context.Background(), project, cwd, name, target, force, dryRun)
}

func (service Service) RenameContext(ctx context.Context, project, cwd, name, target string, force, dryRun bool) (RenameOutcome, error) {
	if err := ctx.Err(); err != nil {
		return RenameOutcome{}, err
	}
	result := RenameOutcome{DryRun: dryRun}
	if strings.TrimSpace(name) == "" {
		return result, output.Usage("old source name must not be empty", "")
	}
	if strings.TrimSpace(target) == "" {
		return result, output.Usage("rename target must not be empty", "")
	}
	layout, layoutErr := projectLayout(project)
	targetPath := target
	if !filepath.IsAbs(targetPath) {
		targetPath = filepath.Join(cwd, targetPath)
	}
	targetRelative, relErr := relativePath(project, targetPath)
	requestedName := filepath.Base(filepath.Dir(targetRelative))
	if layoutErr == nil && relErr == nil && collectionName.MatchString(requestedName) && filepath.ToSlash(targetRelative) == collectionLocation(layout.Sources, requestedName) {
		committed, err := recoverLocalCollection(ctx, project, layout.Sources, name, "rename", requestedName, dryRun)
		if err != nil {
			return result, err
		}
		if committed {
			relative := collectionLocation(layout.Sources, requestedName)
			if filepath.Base(name) == store.CollectionDescriptor {
				name = filepath.Base(filepath.Dir(name))
			}
			result.Before.Name, result.After.Name, result.After.Path = name, requestedName, &relative
			return result, nil
		}
	}
	document, err := readIndex(project)
	if err != nil {
		return result, err
	}
	items := sourceEntries(document.Value)
	name, err = ResolveSelector(items, name)
	if err != nil {
		return result, err
	}
	pos := -1
	for i, item := range items {
		if item.Name == name {
			pos = i
			break
		}
	}
	if pos < 0 {
		return result, notFound(name)
	}
	if items[pos].Collection != nil {
		return service.renameCollection(ctx, project, cwd, target, document, items, pos, force, dryRun)
	}
	resolved, err := content.ResolvePathSelector(target, cwd, &project, "project")
	if err != nil {
		return result, err
	}
	newName, err := DeriveNameFromPath(resolved)
	if err != nil {
		return result, output.Usage("target '"+target+"' has no valid file name", "provide a path ending in a file name")
	}
	if name != newName && !force {
		for _, item := range items {
			if item.Name == newName {
				return result, output.Usage("a source named '"+newName+"' already exists", "use --force to overwrite")
			}
		}
	}
	result.Before = items[pos]
	result.After = items[pos]
	result.After.Name = newName
	if result.Before.Path != nil {
		rel, err := relativePath(project, resolved)
		if err != nil {
			return result, err
		}
		result.After.Path = &rel
	}
	oldFull := ""
	if result.Before.Path != nil {
		oldFull = joinPath(project, *result.Before.Path)
		if _, err := os.Stat(oldFull); err == nil {
			parent := filepath.Dir(resolved)
			if _, err := os.Stat(parent); os.IsNotExist(err) {
				rel, _ := relativePath(project, parent)
				return result, &output.Error{Kind: "not_found", Message: "target directory does not exist: '" + rel + "'", Hint: stringPointer("create the directory first, or choose an existing one")}
			}
			if _, err := os.Stat(resolved); err == nil && resolved != oldFull && !force {
				return result, fileExists(resolved)
			}
		}
	}
	if dryRun {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	var pending *store.PendingRename
	if oldFull != "" && oldFull != resolved {
		if _, err := os.Stat(oldFull); err == nil {
			pending, err = store.BeginRename(oldFull, resolved)
			if err != nil {
				return result, err
			}
		}
	}
	items[pos] = result.After
	updated := document.Value
	updated.Sources = &items
	published, err := service.saveWithContext(ctx, project, document, updated)
	if pending != nil {
		if err != nil && !published {
			return result, errors.Join(err, pending.Rollback())
		}
		err = errors.Join(err, pending.Commit())
	}
	return result, err
}

func stringPointer(value string) *string { return &value }

func (service Service) Move(project, target, selector string, dryRun bool) (MoveOutcome, error) {
	return service.MoveContext(context.Background(), project, target, selector, dryRun)
}

func (service Service) MoveContext(ctx context.Context, project, target, selector string, dryRun bool) (MoveOutcome, error) {
	if err := ctx.Err(); err != nil {
		return MoveOutcome{}, err
	}
	result := MoveOutcome{DryRun: dryRun}
	if project == target {
		return result, output.Usage("source and destination projects must differ", "")
	}
	if recovered, err := service.recoverCollectionMove(ctx, project, target, selector, dryRun); recovered != nil || err != nil {
		if recovered != nil {
			return *recovered, err
		}
		return result, err
	}
	document, err := readIndex(project)
	if err != nil {
		return result, err
	}
	items := sourceEntries(document.Value)
	name, err := ResolveSelector(items, selector)
	if err != nil {
		return result, err
	}
	pos := 0
	for items[pos].Name != name {
		pos++
	}
	if items[pos].Collection != nil {
		return service.moveCollection(ctx, project, target, document, items, pos, dryRun)
	}
	entry := items[pos]
	if entry.Path == nil {
		return result, output.Usage("only local sources can be moved", "")
	}
	filename := fileName(*entry.Path)
	if filename == "" {
		return result, output.Usage("source path has no filename", "")
	}
	newPath := filepath.ToSlash(filepath.Join("sources", entry.Kind, filename))
	destination, err := readIndex(target)
	if err != nil {
		return result, err
	}
	targetItems := sourceEntries(destination.Value)
	for _, item := range targetItems {
		if item.Name == entry.Name || item.Path != nil && *item.Path == newPath {
			return result, output.Usage("destination already contains source '"+entry.Name+"'", "choose a different source name or remove the destination entry")
		}
	}
	result.Name, result.OldPath, result.NewPath = entry.Name, *entry.Path, newPath
	if dryRun {
		return result, nil
	}
	oldFull, newFull := joinPath(project, *entry.Path), joinPath(target, newPath)
	if _, err := os.Stat(oldFull); os.IsNotExist(err) {
		return result, &output.Error{Kind: "not_found", Message: "source file '" + oldFull + "' not found"}
	}
	if _, err := os.Stat(newFull); err == nil {
		return result, output.Usage("destination source path '"+newPath+"' already exists", "remove the destination path before moving")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := os.MkdirAll(filepath.Dir(newFull), 0755); err != nil {
		return result, err
	}
	pending, err := store.BeginRename(oldFull, newFull)
	if err != nil {
		return result, err
	}
	items = append(items[:pos], items[pos+1:]...)
	updated := document.Value
	updated.Sources = &items
	sourcePublished, sourceError := service.saveWithContext(ctx, project, document, updated)
	if sourceError != nil && !sourcePublished {
		return result, errors.Join(sourceError, pending.Rollback())
	}
	entry.Path = &newPath
	targetItems = append(targetItems, entry)
	targetIndex := destination.Value
	targetIndex.Sources = &targetItems
	targetPublished, targetError := service.saveWithContext(ctx, target, destination, targetIndex)
	if targetError != nil && !targetPublished {
		_, restoreError := service.save(project, document, document.Value)
		return result, errors.Join(sourceError, targetError, pending.Rollback(), restoreError)
	}
	return result, errors.Join(sourceError, targetError, pending.Commit())
}

func (service Service) Remove(project, selector string, keepFile, force, dryRun bool) (model.SourceRemoveReport, error) {
	return service.RemoveContext(context.Background(), project, selector, keepFile, force, dryRun)
}

func (service Service) RemoveContext(ctx context.Context, project, selector string, keepFile, force, dryRun bool) (model.SourceRemoveReport, error) {
	if err := ctx.Err(); err != nil {
		return model.SourceRemoveReport{}, err
	}
	report := model.SourceRemoveReport{Force: force, DryRun: dryRun, References: model.JSONArray[model.Reference]{}, SideEffects: model.JSONArray[model.PlannedChange]{}}
	layout, layoutErr := projectLayout(project)
	if layoutErr == nil && !keepFile {
		committed, err := recoverLocalCollection(ctx, project, layout.Sources, selector, "remove", "", dryRun)
		if err != nil {
			return report, err
		}
		if committed {
			name := selector
			if filepath.Base(name) == store.CollectionDescriptor {
				name = filepath.Base(filepath.Dir(name))
			}
			relative := collectionLocation(layout.Sources, name)
			report.Source = model.Source{Name: name, Path: &relative}
			report.FileDeleted = true
			return report, nil
		}
	}
	document, err := readIndex(project)
	if err != nil {
		return report, err
	}
	items := sourceEntries(document.Value)
	name, err := ResolveSelector(items, selector)
	if err != nil {
		return report, err
	}
	pos := -1
	for i, item := range items {
		if item.Name == name {
			pos = i
			break
		}
	}
	if pos < 0 {
		return report, notFound(selector)
	}
	report.Source = items[pos]
	if report.Source.Collection != nil {
		if !keepFile && !force {
			refs, err := collectionReferences(ctx, project, report.Source, document.Value.Articles)
			if err != nil {
				return report, err
			}
			report.References = append(report.References, refs...)
			if err := refuseCollectionReferences(name, refs); err != nil {
				return report, err
			}
		}
	} else if document.Value.Articles != nil {
		for _, article := range *document.Value.Articles {
			path := article.Path
			report.References = append(report.References, model.Reference{FromKind: "article", FromID: article.Title, FromPath: &path, Kind: "index"})
		}
	}
	if report.Source.Collection == nil && len(report.References) > 0 && !force {
		names := []string{}
		for _, ref := range report.References {
			names = append(names, ref.FromID)
		}
		return report, output.Usage("source '"+name+"' is referenced by: "+strings.Join(names, ", ")+". Use --force to remove anyway.", "check which articles reference this source before removal")
	}
	if report.Source.Collection != nil {
		if layoutErr != nil {
			return report, layoutErr
		}
		if err := store.ValidateCollectionBundle(ctx, project, layout.Sources, report.Source); err != nil {
			return report, err
		}
		if !keepFile {
			report.FileDeleted = true
			report.SideEffects = append(report.SideEffects, model.PlannedChange{Op: "remove_directory", Path: filepath.Dir(joinPath(project, *report.Source.Path))})
		}
	}
	file := ""
	if report.Source.Collection == nil && !keepFile && fileKind(report.Source.Kind) && report.Source.Path != nil {
		candidate := joinPath(project, *report.Source.Path)
		if info, err := os.Stat(candidate); err == nil {
			if info.IsDir() {
				return report, &os.PathError{Op: "remove", Path: candidate, Err: syscall.EISDIR}
			}
			file = candidate
			report.FileDeleted = true
			report.SideEffects = append(report.SideEffects, model.PlannedChange{Op: "remove_file", Path: candidate})
		} else if !os.IsNotExist(err) {
			return report, err
		}
	}
	indexPath := filepath.Join(project, "mind-index.yaml")
	report.SideEffects = append(report.SideEffects, model.PlannedChange{Op: "update_yaml", Path: indexPath, Old: &name}, model.PlannedChange{Op: "refresh_index", Path: indexPath})
	if dryRun {
		return report, nil
	}
	if report.Source.Collection != nil {
		updated := document.Value
		items = append(items[:pos], items[pos+1:]...)
		updated.Sources = &items
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if keepFile {
			_, err := service.saveCollection(project, document, updated)
			return report, err
		}
		err := service.applyLocalCollection(ctx, project, layout.Sources, lifecycle.CollectionChange{Operation: "remove", Name: name, Tree: store.RegisteredCollectionTree(report.Source)}, document, updated, nil)
		return report, err
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	var pending *store.PendingRename
	directory := ""
	if file != "" {
		directory, err = os.MkdirTemp(filepath.Dir(file), ".mf-source-remove-*")
		if err != nil {
			return report, err
		}
		pending, err = store.BeginRename(file, filepath.Join(directory, "removed"))
		if err != nil {
			_ = os.RemoveAll(directory)
			return report, err
		}
	}
	items = append(items[:pos], items[pos+1:]...)
	updated := document.Value
	updated.Sources = &items
	published, err := service.saveWithContext(ctx, project, document, updated)
	if pending != nil && err != nil && !published {
		if restore := pending.Rollback(); restore != nil {
			return report, errors.Join(err, restore)
		}
	}
	if directory != "" {
		err = errors.Join(err, os.RemoveAll(directory))
	}
	return report, err
}
