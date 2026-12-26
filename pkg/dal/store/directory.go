package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ReplaceDirectory stages a complete flat directory before publishing it.
// Recovery for multi-entity operations belongs to the lifecycle engine.
func ReplaceDirectory(path string, files map[string][]byte) error {
	return stageDirectory(path, files, true, nil)
}

// CreateDirectory publishes a staged flat directory at an absent destination.
func CreateDirectory(path string, files map[string][]byte) error {
	return stageDirectory(path, files, false, nil)
}

func stageDirectory(path string, files map[string][]byte, replace bool, preserve []string) (writeError error) {
	info, err := os.Lstat(path)
	if replace {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("not a directory: %s", path)
		}
	} else if err == nil {
		return fmt.Errorf("directory destination already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	staging, err := os.MkdirTemp(parent, "."+filepath.Base(path)+".rewrite-*")
	if err != nil {
		return err
	}
	defer func() { writeError = errors.Join(writeError, os.RemoveAll(staging)) }()
	names := make([]string, 0, len(files))
	for name := range files {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
			return fmt.Errorf("invalid directory entry: %q", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := (AtomicWriter{}).Write(filepath.Join(staging, name), files[name], 0o644); err != nil {
			return err
		}
	}
	for _, name := range preserve {
		if err := preserveEntry(filepath.Join(path, name), filepath.Join(staging, name), false); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o755)
	if info != nil {
		mode = info.Mode().Perm()
	}
	if err := os.Chmod(staging, mode); err != nil {
		return err
	}
	if err := (OSFilesystem{}).SyncDir(staging); err != nil {
		return err
	}
	if !replace {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("directory destination already exists: %s", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(staging, path); err != nil {
			return err
		}
		return (OSFilesystem{}).SyncDir(parent)
	}
	backup, err := os.MkdirTemp(parent, "."+filepath.Base(path)+".backup-*")
	if err != nil {
		return err
	}
	if err := os.Remove(backup); err != nil {
		return err
	}
	if err := os.Rename(path, backup); err != nil {
		return err
	}
	if err := os.Rename(staging, path); err != nil {
		return errors.Join(err, os.Rename(backup, path))
	}
	// Publication is complete even if synchronization or cleanup fails.
	if err := (OSFilesystem{}).SyncDir(parent); err != nil {
		return err
	}
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	return (OSFilesystem{}).SyncDir(parent)
}

// ReplaceDirectoryEntries replaces selected entries while retaining all other
// entries without following symlinks. Validation is identical for previews.
func ReplaceDirectoryEntries(path string, files map[string][]byte, removed []string, dryRun bool) error {
	excluded := make(map[string]bool, len(removed))
	for _, name := range removed {
		excluded[name] = true
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var preserve []string
	for _, entry := range entries {
		name := entry.Name()
		if excluded[name] {
			continue
		}
		if _, collision := files[name]; collision {
			return fmt.Errorf("block destination conflicts with preserved entry: %s", name)
		}
		if err := preserveEntry(filepath.Join(path, name), "", true); err != nil {
			return err
		}
		preserve = append(preserve, name)
	}
	for name := range files {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
			return fmt.Errorf("invalid directory entry: %q", name)
		}
	}
	if dryRun {
		return nil
	}
	return stageDirectory(path, files, true, preserve)
}

func preserveEntry(source, destination string, validate bool) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(source)
		if err != nil {
			return err
		}
		if !validate {
			return os.Symlink(target, destination)
		}
	case info.Mode().IsRegular():
		// Hard links retain bytes, permissions and identity without reading contents.
		if !validate {
			return os.Link(source, destination)
		}
	case info.IsDir():
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		if !validate {
			if err := os.Mkdir(destination, 0o700); err != nil {
				return err
			}
		}
		for _, entry := range entries {
			if err := preserveEntry(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name()), validate); err != nil {
				return err
			}
		}
		if !validate {
			return os.Chmod(destination, info.Mode().Perm())
		}
	default:
		return fmt.Errorf("cannot safely preserve special directory entry: %s", source)
	}
	return nil
}
