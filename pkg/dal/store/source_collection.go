package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
)

const CollectionDirectory = ".mf-collections"
const CollectionDescriptor = "entries.md"

func CollectionPath(project, relative string) (string, error) {
	if !filepath.IsLocal(relative) || filepath.ToSlash(filepath.Clean(relative)) != relative {
		return "", errors.New("invalid managed collection path")
	}
	dir := project
	for _, part := range strings.Split(relative, "/") {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("managed collection paths cannot use symlinks")
		}
	}
	return dir, nil
}

func ReadCollectionInput(path string) ([]byte, error) {
	initial, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !initial.Mode().IsRegular() {
		return nil, errors.New("collection requires a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("collection requires a regular file")
	}
	return io.ReadAll(io.LimitReader(f, markdown.CollectionMaxBytes+1))
}

func CollectionDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func ValidateCollection(project, sources string, item model.Source) error {
	c := item.Collection
	canonical := filepath.ToSlash(filepath.Join(sources, CollectionDirectory, item.Name, CollectionDescriptor))
	if c == nil || c.Version != 1 || item.Kind != "file" || item.URL != nil ||
		item.Path == nil || *item.Path != canonical || filepath.Base(item.Name) != item.Name {
		return errors.New("unsupported or invalid Source collection")
	}
	p, err := CollectionPath(project, *item.Path)
	if err != nil {
		return err
	}
	raw, err := ReadCollectionInput(p)
	if err != nil {
		return err
	}
	if CollectionDigest(raw) != c.DescriptorSHA256 {
		return errors.New("collection descriptor digest does not match the index")
	}
	rows, err := markdown.ParseCollection(raw)
	if err != nil {
		return err
	}
	if len(rows) != len(c.Entries) {
		return errors.New("collection descriptor does not match registered entries")
	}
	for i, row := range rows {
		entry := c.Entries[i]
		if entry.Label != row.Label || entry.URL != row.URL || entry.Description != row.Description || entry.Kind != "external" {
			return fmt.Errorf("collection descriptor disagrees with entry %d", i+1)
		}
	}
	return nil
}

func ValidateCollectionSnapshot(project, descriptor string, entry int, snapshot model.SourceCollectionSnapshot) error {
	digest, err := hex.DecodeString(snapshot.SHA256)
	if err != nil || len(digest) != sha256.Size || snapshot.Size < 0 || snapshot.Size > 64<<20 ||
		snapshot.File != fmt.Sprintf("snapshots/%d-%s.body", entry, snapshot.SHA256) {
		return errors.New("invalid snapshot metadata")
	}
	relative := filepath.ToSlash(filepath.Join(filepath.Dir(descriptor), snapshot.File))
	path, err := CollectionPath(project, relative)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != snapshot.Size {
		return errors.New("invalid snapshot size or file type")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, snapshot.Size+1))
	if err != nil {
		return err
	}
	if n != snapshot.Size || hex.EncodeToString(hash.Sum(nil)) != snapshot.SHA256 {
		return errors.New("snapshot digest does not match the index")
	}
	return nil
}

func ValidateCollectionBundle(ctx context.Context, project, sources string, item model.Source) error {
	if err := ValidateCollection(project, sources, item); err != nil {
		return err
	}
	descriptor := *item.Path
	bundle := filepath.Dir(filepath.Join(project, descriptor))
	owned := map[string]bool{CollectionDescriptor: true, "snapshots": true}
	for i, entry := range item.Collection.Entries {
		if entry.Snapshot == nil {
			continue
		}
		if err := ValidateCollectionSnapshot(project, descriptor, i+1, *entry.Snapshot); err != nil {
			return err
		}
		owned[entry.Snapshot.File] = true
	}
	return filepath.WalkDir(bundle, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == bundle {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(bundle, path)
		if err != nil {
			return err
		}
		if !owned[filepath.ToSlash(rel)] || d.Type()&os.ModeSymlink != 0 || d.IsDir() != (rel == "snapshots") {
			if rel == SnapshotTransaction && d.IsDir() {
				return fmt.Errorf("snapshot recovery is pending; retry source snapshot before changing the bundle")
			}
			return fmt.Errorf("unrecognized content in managed bundle: %s", rel)
		}
		return nil
	})
}
