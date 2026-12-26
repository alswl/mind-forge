package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// PublishFile stages bytes or a symlink and keeps the previous file until metadata commits.
func PublishFile(destination string, raw []byte, mode os.FileMode, link string, commit func() (bool, error)) (result error) {
	return publishStaged(destination, raw, mode, link, false, commit)
}

// PublishNewFile installs staged bytes only if destination does not exist.
func PublishNewFile(destination string, raw []byte, mode os.FileMode, commit func() (bool, error)) error {
	return publishStaged(destination, raw, mode, "", true, commit)
}

// PublishNewSymlink installs a symlink only if destination is absent.
func PublishNewSymlink(destination, target string, commit func() (bool, error)) error {
	return publishStaged(destination, nil, 0, target, true, commit)
}

func publishStaged(destination string, raw []byte, mode os.FileMode, link string, exclusive bool, commit func() (bool, error)) (result error) {
	if info, err := os.Lstat(destination); err == nil && info.IsDir() && !exclusive {
		return &os.PathError{Op: "remove", Path: destination, Err: syscall.EISDIR}
	}
	directory, err := os.MkdirTemp(filepath.Dir(destination), ".mf-publish-*")
	if err != nil {
		return err
	}
	retain := false
	defer func() {
		if !retain {
			result = errors.Join(result, os.RemoveAll(directory))
		}
	}()
	staged := filepath.Join(directory, "content")
	if link != "" {
		err = os.Symlink(link, staged)
	} else {
		err = (AtomicWriter{}).Write(staged, raw, mode)
	}
	if err != nil {
		return err
	}
	if exclusive {
		// os.Link follows symlinks on some platforms. Create the final link
		// exclusively and retain its identity for rollback instead.
		if link != "" {
			err = os.Symlink(link, destination)
		} else {
			err = os.Link(staged, destination)
		}
		if err != nil {
			return err
		}
		identityPath := staged
		if link != "" {
			identityPath = destination
		}
		installed, err := os.Lstat(identityPath)
		if err != nil {
			return err
		}
		published, err := commit()
		if err != nil && !published {
			if rollback := removePublishedFile(installed, destination); rollback != nil {
				retain = true
				return errors.Join(err, fmt.Errorf("publication rollback failed; staged bytes remain in %s: %w", staged, rollback))
			}
			return err
		}
		return err
	}
	pending, err := BeginRename(staged, destination)
	if err != nil {
		return err
	}
	published, err := commit()
	if err != nil && !published {
		if rollback := pending.Rollback(); rollback != nil {
			retain = true
			return errors.Join(err, fmt.Errorf("publication rollback failed; backup may remain in %s: %w", pending.directory, rollback))
		}
		return err
	}
	return errors.Join(err, pending.Commit())
}

// An independent writer may have replaced the destination after installation.
func removeStagedLink(staged, destination string) error {
	original, err := os.Lstat(staged)
	if err != nil {
		return err
	}
	return removePublishedFile(original, destination)
}

func removePublishedFile(original os.FileInfo, destination string) error {
	current, err := os.Lstat(destination)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(original, current) {
		return fmt.Errorf("publication rollback refused to remove changed destination: %s", destination)
	}
	return os.Remove(destination)
}

// PublishStagedFile links an already flushed file into an absent destination.
// Ownership of the staging path stays with the caller.
func PublishStagedFile(staged, destination string, commit func() (bool, error)) error {
	if err := os.Link(staged, destination); err != nil {
		return err
	}
	if err := (OSFilesystem{}).SyncDir(filepath.Dir(destination)); err != nil {
		return errors.Join(err, removeStagedLink(staged, destination))
	}
	published, err := commit()
	if err != nil && !published {
		return errors.Join(err, removeStagedLink(staged, destination))
	}
	return err
}
