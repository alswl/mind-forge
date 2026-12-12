package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func validateBundle(project, sources string, item model.Source) error {
	if err := store.ValidateCollection(project, sources, item); err != nil {
		return err
	}
	descriptor := *item.Path
	bundle := filepath.Dir(joinPath(project, descriptor))
	owned := map[string]bool{store.CollectionDescriptor: true, "snapshots": true}
	for i, entry := range item.Collection.Entries {
		if entry.Snapshot == nil {
			continue
		}
		if err := store.ValidateCollectionSnapshot(project, descriptor, i+1, *entry.Snapshot); err != nil {
			return err
		}
		owned[entry.Snapshot.File] = true
	}
	return filepath.WalkDir(bundle, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == bundle {
			return err
		}
		rel, err := filepath.Rel(bundle, path)
		if err != nil {
			return err
		}
		if !owned[filepath.ToSlash(rel)] || d.Type()&os.ModeSymlink != 0 || d.IsDir() != (rel == "snapshots") {
			if rel == snapshotTransaction && d.IsDir() {
				return fmt.Errorf("snapshot recovery is pending; retry source snapshot before changing the bundle")
			}
			return fmt.Errorf("unrecognized content in managed bundle: %s", rel)
		}
		return nil
	})
}

func collectionLocation(sources, name string) string {
	return filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, name, store.CollectionDescriptor))
}

func (service Service) renameCollection(project, cwd, target string, doc *store.IndexDocument, items []model.Source, pos int, force, dryRun bool) (RenameOutcome, error) {
	result := RenameOutcome{Before: items[pos], After: items[pos], DryRun: dryRun}
	layout, err := projectLayout(project)
	if err != nil {
		return result, err
	}
	if err := validateBundle(project, layout.Sources, items[pos]); err != nil {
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
		refs, err := collectionReferences(project, result.Before, doc.Value.Articles)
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
	items[pos] = result.After
	updated := doc.Value
	updated.Sources = &items
	old := filepath.Dir(joinPath(project, *result.Before.Path))
	pending, err := store.BeginRename(old, destination)
	if err != nil {
		return result, err
	}
	published, err := service.saveCollection(project, doc, updated)
	if err != nil && !published {
		return result, errors.Join(err, pending.Rollback())
	}
	return result, errors.Join(err, pending.Commit())
}

func absentCollectionDestination(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return output.Usage("collection destination already exists", "")
}

type collectionMoveJournal struct {
	Name, OldPath, NewPath     string
	Target                     string
	SourceDigest, TargetDigest string
}

func collectionMoveJournalPath(project, sources, name string) (string, error) {
	return store.CollectionPath(project, filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, ".move-"+name+".json")))
}

func (service Service) moveCollection(project, target string, sourceDoc *store.IndexDocument, items []model.Source, pos int, dryRun bool) (MoveOutcome, error) {
	item := items[pos]
	result := MoveOutcome{Name: item.Name, DryRun: dryRun}
	sourceLayout, err := projectLayout(project)
	if err != nil {
		return result, err
	}
	if err := validateBundle(project, sourceLayout.Sources, item); err != nil {
		return result, err
	}
	refs, err := collectionReferences(project, item, sourceDoc.Value.Articles)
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
	targetDoc, err := readIndex(target)
	if err != nil {
		return result, err
	}
	result.OldPath = *item.Path
	result.NewPath = collectionLocation(targetLayout.Sources, item.Name)
	targetItems := sourceEntries(targetDoc.Value)
	for _, prior := range targetItems {
		if prior.Name == item.Name || prior.Path != nil && *prior.Path == result.NewPath {
			return result, NameCollisionError(item.Name, nil)
		}
	}
	full, err := store.CollectionPath(target, result.NewPath)
	if err != nil {
		return result, err
	}
	dest := filepath.Dir(full)
	if err := absentCollectionDestination(dest); err != nil {
		return result, err
	}
	journalPath, err := collectionMoveJournalPath(project, sourceLayout.Sources, item.Name)
	if err != nil {
		return result, err
	}
	if err := absentCollectionDestination(journalPath); err != nil {
		return result, err
	}
	if dryRun {
		return result, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return result, err
	}
	before, err := json.Marshal(item)
	if err != nil {
		return result, err
	}
	item.Path = &result.NewPath
	after, err := json.Marshal(item)
	if err != nil {
		return result, err
	}
	intent := collectionMoveJournal{Name: item.Name, OldPath: result.OldPath, NewPath: result.NewPath, Target: target, SourceDigest: store.CollectionDigest(before), TargetDigest: store.CollectionDigest(after)}
	raw, err := json.Marshal(intent)
	if err != nil {
		return result, err
	}
	if err := (store.AtomicWriter{}).Write(journalPath, raw, 0o600); err != nil {
		return result, err
	}
	old := filepath.Dir(joinPath(project, result.OldPath))
	pending, err := store.BeginRename(old, dest)
	if err != nil {
		return result, errors.Join(err, os.Remove(journalPath))
	}
	if err := errors.Join((store.OSFilesystem{}).SyncDir(filepath.Dir(old)), (store.OSFilesystem{}).SyncDir(filepath.Dir(dest))); err != nil {
		return result, err
	}
	targetItems = append(targetItems, item)
	targetUpdated := targetDoc.Value
	targetUpdated.Sources = &targetItems
	targetPublished, targetErr := service.saveCollection(target, targetDoc, targetUpdated)
	if targetErr != nil && !targetPublished {
		if rollback := pending.Rollback(); rollback != nil {
			return result, errors.Join(targetErr, rollback)
		}
		return result, errors.Join(targetErr, os.Remove(journalPath))
	}
	sourceUpdated := sourceDoc.Value
	items = slices.Delete(items, pos, pos+1)
	sourceUpdated.Sources = &items
	published, sourceErr := service.saveCollection(project, sourceDoc, sourceUpdated)
	if !published {
		return result, errors.Join(sourceErr, targetErr, fmt.Errorf("collection move is pending; retry the same source move to recover"))
	}
	return result, errors.Join(sourceErr, targetErr, pending.Commit(), os.Remove(journalPath))
}

// Recover only the exact pending move. Refuse unexpected files and index state.
func (service Service) recoverCollectionMove(project, target, selector string, dryRun bool) (*MoveOutcome, error) {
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
	}
	if !collectionName.MatchString(name) {
		return nil, nil
	}
	jp, err := collectionMoveJournalPath(project, sl.Sources, name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(jp)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var j collectionMoveJournal
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, err
	}
	result := &MoveOutcome{Name: name, OldPath: j.OldPath, NewPath: j.NewPath, DryRun: dryRun}
	if j.Name != name || j.Target != target || j.OldPath != collectionLocation(sl.Sources, name) || j.NewPath != collectionLocation(tl.Sources, name) {
		return result, errors.New("pending collection move does not match this destination")
	}
	doc, err := readIndex(project)
	if err != nil {
		return result, err
	}
	td, err := readIndex(target)
	if err != nil {
		return result, err
	}
	sourceItems, targetItems := sourceEntries(doc.Value), sourceEntries(td.Value)
	find := func(items []model.Source) int {
		return slices.IndexFunc(items, func(item model.Source) bool { return item.Name == name })
	}
	si, ti := find(sourceItems), find(targetItems)
	matches := func(item model.Source, expected, digest string) bool {
		raw, err := json.Marshal(item)
		return err == nil && item.Path != nil && *item.Path == expected && item.Collection != nil && store.CollectionDigest(raw) == digest
	}
	if si >= 0 && !matches(sourceItems[si], j.OldPath, j.SourceDigest) || ti >= 0 && !matches(targetItems[ti], j.NewPath, j.TargetDigest) || si < 0 && ti < 0 {
		return result, errors.New("unexpected index state for pending collection move")
	}
	if dryRun {
		return result, nil
	}
	op, err := store.CollectionPath(project, j.OldPath)
	if err != nil {
		return result, err
	}
	np, err := store.CollectionPath(target, j.NewPath)
	if err != nil {
		return result, err
	}
	if ti < 0 {
		if _, err := os.Lstat(op); os.IsNotExist(err) {
			item := sourceItems[si]
			item.Path = &j.NewPath
			if err := validateBundle(target, tl.Sources, item); err != nil {
				return result, err
			}
			if err := absentCollectionDestination(filepath.Dir(op)); err != nil {
				return result, err
			}
			if err := os.Rename(filepath.Dir(np), filepath.Dir(op)); err != nil {
				return result, err
			}
		}
		if err := validateBundle(project, sl.Sources, sourceItems[si]); err != nil {
			return result, err
		}
		if err := absentCollectionDestination(filepath.Dir(np)); err != nil {
			return result, err
		}
		if err := os.Remove(jp); err != nil {
			return result, err
		}
		return nil, nil
	}
	if err := validateBundle(target, tl.Sources, targetItems[ti]); err != nil {
		return result, err
	}
	if err := absentCollectionDestination(filepath.Dir(op)); err != nil {
		return result, err
	}
	if si >= 0 {
		proposed := doc.Value
		sourceItems = slices.Delete(sourceItems, si, si+1)
		proposed.Sources = &sourceItems
		if _, err := service.saveCollection(project, doc, proposed); err != nil {
			return result, err
		}
	}
	return result, os.Remove(jp)
}
