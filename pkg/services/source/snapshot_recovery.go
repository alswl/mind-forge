package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

const snapshotTransaction = ".snapshot-transaction"

type snapshotJournal struct {
	Descriptor string
	Entry      int
	Device     uint64
	Inode      uint64
	Prior      *model.SourceCollectionSnapshot
	Next       *model.SourceCollectionSnapshot
}

func snapshotWorkDir(project, descriptor string) (string, error) {
	return store.CollectionPath(project, filepath.ToSlash(filepath.Join(filepath.Dir(descriptor), snapshotTransaction)))
}

func startSnapshot(project string, item model.Source, ordinal int) (*os.File, snapshotJournal, error) {
	dir, err := snapshotWorkDir(project, *item.Path)
	if err != nil {
		return nil, snapshotJournal{}, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, snapshotJournal{}, err
	}
	if err := (store.OSFilesystem{}).SyncDir(filepath.Dir(dir)); err != nil {
		return nil, snapshotJournal{}, err
	}
	journal := snapshotJournal{
		Descriptor: item.Collection.DescriptorSHA256, Entry: ordinal,
		Prior: item.Collection.Entries[ordinal-1].Snapshot,
	}
	if err := writeSnapshotJournal(dir, journal); err != nil {
		return nil, journal, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "stage.body"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, journal, err
	}
	info, err := f.Stat()
	if err == nil {
		journal.Device, journal.Inode = snapshotIdentity(info)
		err = writeSnapshotJournal(dir, journal)
	}
	if err != nil {
		return nil, journal, errors.Join(err, f.Close())
	}
	return f, journal, nil
}

func writeSnapshotJournal(dir string, journal snapshotJournal) error {
	raw, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	return (store.AtomicWriter{}).Write(filepath.Join(dir, "intent.json"), raw, 0o600)
}

func snapshotIdentity(info os.FileInfo) (uint64, uint64) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Dev), stat.Ino
	}
	return 0, 0
}

func sameSnapshot(left, right *model.SourceCollectionSnapshot) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

// recoverSnapshot uses the committed index as the decision record. It never
// adopts or removes unrecorded files, even when their names look managed.
func (service Service) recoverSnapshot(project string, item model.Source) error {
	dir, err := snapshotWorkDir(project, *item.Path)
	if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return os.Remove(dir)
	}
	for _, file := range files {
		if file.Name() != "intent.json" && file.Name() != "stage.body" || !file.Type().IsRegular() {
			return fmt.Errorf("unrecognized snapshot recovery file: %s", file.Name())
		}
	}
	intent := filepath.Join(dir, "intent.json")
	raw, err := os.ReadFile(intent)
	if err != nil {
		return err
	}
	var journal snapshotJournal
	if err := json.Unmarshal(raw, &journal); err != nil {
		return err
	}
	if journal.Entry < 1 || journal.Entry > len(item.Collection.Entries) || journal.Descriptor != item.Collection.DescriptorSHA256 {
		return errors.New("snapshot recovery does not match the registered collection")
	}
	staged := filepath.Join(dir, "stage.body")
	stage, err := os.Lstat(staged)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if stage != nil {
		device, inode := snapshotIdentity(stage)
		if inode == 0 || device != journal.Device || inode != journal.Inode || !stage.Mode().IsRegular() {
			return errors.New("snapshot recovery staging file identity has changed")
		}
	}
	current := item.Collection.Entries[journal.Entry-1].Snapshot
	switch {
	case journal.Next != nil && !sameSnapshot(journal.Prior, journal.Next) && sameSnapshot(current, journal.Next):
		if err := store.ValidateCollectionSnapshot(project, *item.Path, journal.Entry, *current); err != nil {
			return err
		}
		if journal.Prior != nil {
			if err := service.retireSnapshot(project, *item.Path, journal.Entry, *journal.Prior); err != nil {
				return err
			}
		}
	case sameSnapshot(current, journal.Prior):
		if current != nil {
			if err := store.ValidateCollectionSnapshot(project, *item.Path, journal.Entry, *current); err != nil {
				return err
			}
		}
		if journal.Next != nil && !sameSnapshot(current, journal.Next) {
			next := filepath.Join(filepath.Dir(*item.Path), filepath.FromSlash(journal.Next.File))
			destination, err := store.CollectionPath(project, filepath.ToSlash(next))
			if err != nil {
				return err
			}
			published, err := os.Lstat(destination)
			if err == nil {
				if stage == nil || !os.SameFile(stage, published) {
					return errors.New("snapshot recovery refused to remove a different destination file")
				}
				if err := store.ValidateCollectionSnapshot(project, *item.Path, journal.Entry, *journal.Next); err != nil {
					return err
				}
				if err := os.Remove(destination); err != nil {
					return err
				}
			} else if !os.IsNotExist(err) {
				return err
			}
		}
	default:
		return errors.New("snapshot recovery conflicts with newer indexed data")
	}
	if stage != nil {
		if err := os.Remove(staged); err != nil {
			return err
		}
	}
	if err := os.Remove(intent); err != nil {
		return err
	}
	return os.Remove(dir)
}

func (service Service) retireSnapshot(project, descriptor string, entry int, prior model.SourceCollectionSnapshot) error {
	// Validate the metadata and bytes before deleting anything. A missing file
	// means the prior attempt already removed it.
	if err := store.ValidateCollectionSnapshot(project, descriptor, entry, prior); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	relative := filepath.ToSlash(filepath.Join(filepath.Dir(descriptor), prior.File))
	file, err := store.CollectionPath(project, relative)
	if err != nil {
		return err
	}
	if service.removeSnapshotFile != nil {
		return service.removeSnapshotFile(file)
	}
	return os.Remove(file)
}
