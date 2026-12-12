package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/dal/store"
)

// CollectionChange records a single-project index transition and the only
// bundle paths that the transition may affect.
type CollectionChange struct {
	Operation, Name, NewName string
	Stage                    string
	Device, Inode            uint64
	Before, After            string
	Tree                     store.CollectionTree
}

func collectionChangePaths(project, sources string, change CollectionChange) (intent, old, next string, err error) {
	makePath := func(name string) (string, error) {
		if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
			return "", errors.New("invalid collection recovery path")
		}
		return store.CollectionPath(project, filepath.ToSlash(filepath.Join(sources, store.CollectionDirectory, name)))
	}
	if change.Name == "" || change.Name == "." || change.Name == ".." || filepath.Base(change.Name) != change.Name {
		return "", "", "", errors.New("invalid collection recovery name")
	}
	intent, err = makePath(".local-" + change.Name + ".json")
	if err != nil {
		return
	}
	switch change.Operation {
	case "register":
		if change.Stage == "" {
			break
		}
		if !strings.HasPrefix(change.Stage, ".register-"+change.Name+"-") {
			return "", "", "", errors.New("invalid collection staging path")
		}
		old, err = makePath(change.Stage)
		if err == nil {
			next, err = makePath(change.Name)
		}
	case "rename":
		old, err = makePath(change.Name)
		if err == nil {
			next, err = makePath(change.NewName)
		}
	case "remove":
		old, err = makePath(change.Name)
		if err == nil {
			next, err = makePath(".local-" + change.Name + ".stage")
		}
	default:
		err = errors.New("unknown collection recovery operation")
	}
	return
}

// RecoverCollectionChange rolls back an uncommitted filesystem change or
// completes cleanup after an index commit. It refuses a conflicting index,
// modified bundle, or unexpected file rather than guessing ownership.
func RecoverCollectionChange(ctx context.Context, project, sources, name, operation, newName string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	intent, _, _, err := collectionChangePaths(project, sources, CollectionChange{Operation: operation, Name: name, NewName: newName})
	if err != nil {
		return false, err
	}
	raw, err := store.ReadCollectionJournal(intent)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var change CollectionChange
	if err := json.Unmarshal(raw, &change); err != nil {
		return false, err
	}
	if change.Name != name || change.Operation != operation || change.NewName != newName {
		return false, errors.New("another collection operation is pending; retry its original command")
	}
	return recoverCollectionChange(ctx, project, sources, change)
}

func recoverCollectionChange(ctx context.Context, project, sources string, change CollectionChange) (bool, error) {
	intent, old, next, err := collectionChangePaths(project, sources, change)
	if err != nil {
		return false, err
	}
	digest, err := store.ReadCollectionIndexDigest(project)
	if err != nil {
		return false, err
	}
	committed := digest == change.After
	if !committed && digest != change.Before {
		return false, errors.New("collection recovery conflicts with the current index")
	}
	before, err := store.ReadCollectionTree(ctx, old)
	if err != nil {
		return committed, err
	}
	after, err := store.ReadCollectionTree(ctx, next)
	if err != nil {
		return committed, err
	}
	for path, tree := range map[string]store.CollectionTree{old: before, next: after} {
		if len(tree) != 0 {
			if err := store.CheckCollectionDirectoryIdentity(path, change.Device, change.Inode); err != nil {
				return committed, err
			}
		}
	}
	if before != nil && after != nil {
		return committed, errors.New("both collection recovery paths are occupied")
	}
	if err := ctx.Err(); err != nil {
		return committed, err
	}

	switch {
	case committed && change.Operation == "remove":
		if before != nil {
			return true, errors.New("removed collection path has been occupied")
		}
		if err := removeCollectionSubset(next, after, change.Tree); err != nil {
			return true, err
		}
	case committed:
		if !maps.Equal(after, change.Tree) {
			return true, errors.New("committed collection bundle has changed")
		}
	case change.Operation == "register":
		if err := removeCollectionSubset(old, before, change.Tree); err != nil {
			return false, err
		}
		if err := removeCollectionSubset(next, after, change.Tree); err != nil {
			return false, err
		}
	case after != nil:
		if !maps.Equal(after, change.Tree) {
			return false, errors.New("pending collection bundle has changed")
		}
		if err := store.RenameCollectionDirectory(next, old); err != nil {
			return false, err
		}
	case !maps.Equal(before, change.Tree):
		return false, errors.New("pending collection bundle is missing or has changed")
	}
	return committed, store.RemoveCollectionJournal(intent)
}

func removeCollectionSubset(path string, actual, recorded store.CollectionTree) error {
	for key, digest := range actual {
		if recorded[key] != digest {
			return fmt.Errorf("unrecognized or changed collection recovery file: %s", key)
		}
	}
	if len(actual) == 0 {
		return nil
	}
	return store.RemoveRecordedCollection(path, actual)
}

// ApplyCollectionChange durably records the intent before moving a bundle.
// If publication fails, recovery uses the on-disk index to select a side.
func ApplyCollectionChange(ctx context.Context, project, sources string, change CollectionChange, descriptor []byte, commit func() (bool, error), checkpoint func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	intent, _, _, err := collectionChangePaths(project, sources, change)
	if err != nil {
		return err
	}
	if err := store.EnsureCollectionParent(intent); err != nil {
		return err
	}
	if change.Operation == "register" {
		change.Stage, err = store.CreateCollectionStage(filepath.Dir(intent), change.Name)
		if err != nil {
			return err
		}
	}
	intent, old, next, err := collectionChangePaths(project, sources, change)
	if err != nil {
		return err
	}
	if err := store.RequireAbsentCollectionPath(next); err != nil {
		return err
	}
	change.Device, change.Inode, err = store.CollectionDirectoryIdentity(old)
	if err != nil {
		return err
	}
	if change.Operation == "register" {
		change.Tree = store.CollectionTree{".": "directory", store.CollectionDescriptor: store.CollectionDigest(descriptor)}
	} else {
		actual, err := store.ReadCollectionTree(ctx, old)
		if err != nil {
			return err
		}
		if actual["snapshots"] == "directory" {
			change.Tree["snapshots"] = "directory"
		}
		if !maps.Equal(actual, change.Tree) {
			return errors.New("collection bundle contains unrecognized or changed files")
		}
	}
	current, err := store.ReadCollectionIndexDigest(project)
	if err != nil {
		return err
	}
	if current != change.Before {
		return errors.New("collection index changed before publication")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(change)
	if err != nil {
		return err
	}
	if err := store.PublishNewFile(intent, raw, 0o600, func() (bool, error) {
		err := (store.OSFilesystem{}).SyncDir(filepath.Dir(intent))
		return true, err
	}); err != nil {
		return err
	}
	if change.Operation == "register" {
		if err := store.WriteCollectionDescriptor(old, descriptor); err != nil {
			return err
		}
	}
	if err := store.RenameCollectionDirectory(old, next); err != nil {
		return err
	}
	if checkpoint != nil {
		if err := checkpoint("bundle-moved"); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		_, recoveryErr := recoverCollectionChange(context.WithoutCancel(ctx), project, sources, change)
		return errors.Join(err, recoveryErr)
	}
	tree, err := store.ReadCollectionTree(ctx, next)
	if err != nil || !maps.Equal(tree, change.Tree) {
		if err == nil {
			err = errors.New("collection bundle changed before index publication")
		}
		_, recoveryErr := recoverCollectionChange(context.WithoutCancel(ctx), project, sources, change)
		return errors.Join(err, recoveryErr)
	}
	if err := store.CheckCollectionDirectoryIdentity(next, change.Device, change.Inode); err != nil {
		return err
	}
	published, err := commit()
	if published && checkpoint != nil {
		if fault := checkpoint("index-committed"); fault != nil {
			return errors.Join(err, fault)
		}
	}
	_, recoveryErr := recoverCollectionChange(context.WithoutCancel(ctx), project, sources, change)
	return errors.Join(err, recoveryErr)
}
