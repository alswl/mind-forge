package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/alswl/mind-forge/pkg/common/model"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

func (index *IndexDocument) CollectionIndexDigests(updated func() ([]byte, error)) (string, string, error) {
	next, err := updated()
	return CollectionDigest(index.document.raw), CollectionDigest(next), err
}

func ReadCollectionIndexDigest(project string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
	if os.IsNotExist(err) {
		err = nil
	}
	return CollectionDigest(raw), err
}

type CollectionTree map[string]string

func ReadCollectionTree(ctx context.Context, root string) (CollectionTree, error) {
	tree := CollectionTree{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(relative)
		if entry.IsDir() {
			tree[key] = "directory"
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected file type in collection: %s", key)
		}
		file, err := os.Open(name)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, copyErr := io.Copy(hash, file)
		if err := errors.Join(copyErr, file.Close()); err != nil {
			return err
		}
		tree[key] = hex.EncodeToString(hash.Sum(nil))
		return nil
	})
	if os.IsNotExist(err) && len(tree) == 0 {
		return nil, nil
	}
	return tree, err
}

func RemoveRecordedCollection(root string, tree CollectionTree) error {
	keys := make([]string, 0, len(tree))
	for key := range tree {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return strings.Count(keys[i], "/") > strings.Count(keys[j], "/") ||
			strings.Count(keys[i], "/") == strings.Count(keys[j], "/") && keys[i] > keys[j]
	})
	for _, key := range keys {
		path := filepath.Join(root, filepath.FromSlash(key))
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return (OSFilesystem{}).SyncDir(filepath.Dir(root))
}

func RenameCollectionDirectory(from, to string) error {
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		if err == nil {
			return fmt.Errorf("collection destination already exists: %s", to)
		}
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return errors.Join((OSFilesystem{}).SyncDir(filepath.Dir(from)), (OSFilesystem{}).SyncDir(filepath.Dir(to)))
}

func WriteCollectionDescriptor(root string, raw []byte) error {
	return (AtomicWriter{}).Write(filepath.Join(root, CollectionDescriptor), raw, 0o600)
}

const SnapshotTransaction = ".snapshot-transaction"

func CollectionFileIdentity(info os.FileInfo) (uint64, uint64) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Dev), stat.Ino
	}
	return 0, 0
}

func CreateSnapshotStage(dir string) (*os.File, error) {
	return os.OpenFile(filepath.Join(dir, "stage.body"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}

func PrepareCollectionDirectory(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	return (OSFilesystem{}).SyncDir(filepath.Dir(dir))
}

func CreateCollectionStage(parent, name string) (string, error) {
	stage, err := os.MkdirTemp(parent, ".register-"+name+"-")
	if err != nil {
		return "", err
	}
	return filepath.Base(stage), (OSFilesystem{}).SyncDir(parent)
}

func EnsureCollectionParent(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0o700)
}

func RequireAbsentCollectionPath(path string) error {
	_, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil {
		return fmt.Errorf("collection destination already exists: %s", path)
	}
	return err
}

func CollectionDirectoryIdentity(path string) (uint64, uint64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	if !info.IsDir() {
		return 0, 0, errors.New("collection path must be a directory")
	}
	device, inode := CollectionFileIdentity(info)
	if inode == 0 {
		return 0, 0, errors.New("cannot identify collection directory")
	}
	return device, inode, nil
}

func CheckCollectionDirectoryIdentity(path string, device, inode uint64) error {
	actualDevice, actualInode, err := CollectionDirectoryIdentity(path)
	if err != nil {
		return err
	}
	if device != actualDevice || inode != actualInode {
		return errors.New("collection recovery directory identity has changed")
	}
	return nil
}

func ReadCollectionJournal(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, errors.New("invalid collection recovery journal")
	}
	return os.ReadFile(path)
}

func WriteCollectionJournal(path string, raw []byte) error {
	return (AtomicWriter{}).Write(path, raw, 0o600)
}

func RemoveCollectionJournal(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return (OSFilesystem{}).SyncDir(filepath.Dir(path))
}

// RegisteredCollectionTree describes the only file contents a collection owns.
func RegisteredCollectionTree(item model.Source) CollectionTree {
	tree := CollectionTree{".": "directory", CollectionDescriptor: item.Collection.DescriptorSHA256}
	for _, entry := range item.Collection.Entries {
		if entry.Snapshot != nil {
			tree["snapshots"] = "directory"
			tree[entry.Snapshot.File] = entry.Snapshot.SHA256
		}
	}
	return tree
}
