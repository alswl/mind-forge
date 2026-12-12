package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type CollectionMoveOutcome struct {
	Name    string `json:"name"`
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
	DryRun  bool   `json:"dry_run"`
}

type CollectionIndexWriter func(string, *store.IndexDocument, model.Index) (bool, error)

func readCollectionIndex(project string) (*store.IndexDocument, error) {
	return store.ReadIndex(filepath.Join(project, "mind-index.yaml"), false)
}

func collectionSources(index model.Index) []model.Source {
	if index.Sources == nil {
		return nil
	}
	return slices.Clone(*index.Sources)
}

func collectionMoveLocation(sources, name string) string {
	return filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, name, store.CollectionDescriptor))
}

type collectionMoveJournal struct {
	Name, OldPath, NewPath     string
	Target                     string
	SourceDigest, TargetDigest string
}

func collectionMoveJournalPath(project, sources, name string) (string, error) {
	return store.CollectionPath(project, filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, ".move-"+name+".json")))
}

func MoveCollection(ctx context.Context, project, target, sourceSources, targetSources string, sourceDoc *store.IndexDocument, items []model.Source, pos int, dryRun bool, save CollectionIndexWriter) (CollectionMoveOutcome, error) {
	item := items[pos]
	result := CollectionMoveOutcome{Name: item.Name, DryRun: dryRun}
	targetDoc, err := readCollectionIndex(target)
	if err != nil {
		return result, err
	}
	result.OldPath = *item.Path
	result.NewPath = collectionMoveLocation(targetSources, item.Name)
	targetItems := collectionSources(targetDoc.Value)
	for _, prior := range targetItems {
		if prior.Name == item.Name || prior.Path != nil && *prior.Path == result.NewPath {
			return result, output.Usage("source name '"+item.Name+"' is already registered", "choose a unique --name")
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
	journalPath, err := collectionMoveJournalPath(project, sourceSources, item.Name)
	if err != nil {
		return result, err
	}
	if err := absentCollectionDestination(journalPath); err != nil {
		return result, err
	}
	if dryRun {
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := store.EnsureCollectionParent(dest); err != nil {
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
	if err := store.WriteCollectionJournal(journalPath, raw); err != nil {
		return result, err
	}
	old := filepath.Dir(filepath.Join(project, result.OldPath))
	pending, err := store.BeginRename(old, dest)
	if err != nil {
		return result, errors.Join(err, store.RemoveCollectionJournal(journalPath))
	}
	if err := errors.Join((store.OSFilesystem{}).SyncDir(filepath.Dir(old)), (store.OSFilesystem{}).SyncDir(filepath.Dir(dest))); err != nil {
		return result, err
	}
	if err := ctx.Err(); err != nil {
		if rollbackErr := pending.Rollback(); rollbackErr != nil {
			return result, errors.Join(err, rollbackErr)
		}
		return result, errors.Join(err, store.RemoveCollectionJournal(journalPath))
	}
	targetItems = append(targetItems, item)
	targetUpdated := targetDoc.Value
	targetUpdated.Sources = &targetItems
	targetPublished, targetErr := save(target, targetDoc, targetUpdated)
	if targetErr != nil && !targetPublished {
		if rollback := pending.Rollback(); rollback != nil {
			return result, errors.Join(targetErr, rollback)
		}
		return result, errors.Join(targetErr, store.RemoveCollectionJournal(journalPath))
	}
	sourceUpdated := sourceDoc.Value
	items = slices.Delete(items, pos, pos+1)
	sourceUpdated.Sources = &items
	if err := ctx.Err(); err != nil {
		return result, err
	}
	published, sourceErr := save(project, sourceDoc, sourceUpdated)
	if !published {
		return result, errors.Join(sourceErr, targetErr, fmt.Errorf("collection move is pending; retry the same source move to recover"))
	}
	return result, errors.Join(sourceErr, targetErr, pending.Commit(), store.RemoveCollectionJournal(journalPath))
}

// RecoverCollectionMove verifies the saved intent before restoring either index.
func RecoverCollectionMove(ctx context.Context, project, target, sourceSources, targetSources, name string, dryRun bool, save CollectionIndexWriter) (*CollectionMoveOutcome, error) {
	jp, err := collectionMoveJournalPath(project, sourceSources, name)
	if err != nil {
		return nil, err
	}
	raw, err := store.ReadCollectionJournal(jp)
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
	result := &CollectionMoveOutcome{Name: name, OldPath: j.OldPath, NewPath: j.NewPath, DryRun: dryRun}
	if j.Name != name || j.Target != target || j.OldPath != collectionMoveLocation(sourceSources, name) || j.NewPath != collectionMoveLocation(targetSources, name) {
		return result, errors.New("pending collection move does not match this destination")
	}
	doc, err := readCollectionIndex(project)
	if err != nil {
		return result, err
	}
	td, err := readCollectionIndex(target)
	if err != nil {
		return result, err
	}
	sourceItems, targetItems := collectionSources(doc.Value), collectionSources(td.Value)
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
	if err := ctx.Err(); err != nil {
		return result, err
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
		if _, err := (store.OSFilesystem{}).Lstat(op); os.IsNotExist(err) {
			item := sourceItems[si]
			item.Path = &j.NewPath
			if err := store.ValidateCollectionBundle(ctx, target, targetSources, item); err != nil {
				return result, err
			}
			if err := absentCollectionDestination(filepath.Dir(op)); err != nil {
				return result, err
			}
			if err := store.RenameCollectionDirectory(filepath.Dir(np), filepath.Dir(op)); err != nil {
				return result, err
			}
		}
		if err := store.ValidateCollectionBundle(ctx, project, sourceSources, sourceItems[si]); err != nil {
			return result, err
		}
		if err := absentCollectionDestination(filepath.Dir(np)); err != nil {
			return result, err
		}
		if err := store.RemoveCollectionJournal(jp); err != nil {
			return result, err
		}
		return nil, nil
	}
	if err := store.ValidateCollectionBundle(ctx, target, targetSources, targetItems[ti]); err != nil {
		return result, err
	}
	if err := absentCollectionDestination(filepath.Dir(op)); err != nil {
		return result, err
	}
	if si >= 0 {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		proposed := doc.Value
		sourceItems = slices.Delete(sourceItems, si, si+1)
		proposed.Sources = &sourceItems
		if _, err := save(project, doc, proposed); err != nil {
			return result, err
		}
	}
	return result, store.RemoveCollectionJournal(jp)
}
func absentCollectionDestination(path string) error {
	if _, err := (store.OSFilesystem{}).Lstat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return output.Usage("collection destination already exists", "")
}
