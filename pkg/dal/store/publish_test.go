package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublishNewFileCompetingInstallDoesNotReplace(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "post.md")
	installed, finish, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- PublishNewFile(destination, []byte("first"), 0644, func() (bool, error) {
			close(installed)
			<-finish
			return true, nil
		})
	}()
	select {
	case <-installed:
	case err := <-done:
		t.Fatalf("first publication never installed: %v", err)
	}
	competing := PublishNewFile(destination, []byte("second"), 0644, func() (bool, error) {
		return false, errors.New("competing writer unexpectedly reached commit")
	})
	close(finish)
	require.ErrorIs(t, competing, os.ErrExist)
	require.NoError(t, <-done)
	raw, err := os.ReadFile(destination)
	require.NoError(t, err)
	require.Equal(t, "first", string(raw))
}

func TestPublishNewSymlinkCollisionAndRollback(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		t.Run(map[bool]string{true: "occupied", false: "absent"}[occupied], func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "link")
			if occupied {
				require.NoError(t, os.Symlink("original-missing", destination))
			}
			failure := errors.New("commit failed")
			called := false
			err := PublishNewSymlink(destination, "new-missing", func() (bool, error) {
				called = true
				target, e := os.Readlink(destination)
				require.NoError(t, e)
				require.Equal(t, "new-missing", target)
				return false, failure
			})
			if occupied {
				require.ErrorIs(t, err, os.ErrExist)
				require.False(t, called)
				target, e := os.Readlink(destination)
				require.NoError(t, e)
				require.Equal(t, "original-missing", target)
			} else {
				require.ErrorIs(t, err, failure)
				_, e := os.Lstat(destination)
				require.ErrorIs(t, e, os.ErrNotExist)
			}
		})
	}
}

func TestPublishNewSymlinkRollbackPreservesIndependentReplacement(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "link")
	failure := errors.New("commit failed")
	err := PublishNewSymlink(destination, "missing", func() (bool, error) {
		require.NoError(t, os.Remove(destination))
		require.NoError(t, os.WriteFile(destination, []byte("independent"), 0644))
		return false, failure
	})
	require.ErrorIs(t, err, failure)
	raw, readErr := os.ReadFile(destination)
	require.NoError(t, readErr)
	require.Equal(t, "independent", string(raw))
}

func TestPublishNewSymlinkPinsIdentityUntilCommit(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "link")
	failure := errors.New("commit failed")
	err := PublishNewSymlink(destination, "missing", func() (bool, error) {
		// Keep the installed inode alive even on filesystems that immediately
		// reuse the inode number after an unlink.
		staged, err := filepath.Glob(filepath.Join(dir, ".mf-publish-*", "content"))
		require.NoError(t, err)
		require.Len(t, staged, 1)
		pinned, err := os.Lstat(staged[0])
		require.NoError(t, err)
		installed, err := os.Lstat(destination)
		require.NoError(t, err)
		require.True(t, os.SameFile(pinned, installed), "staging must retain the installed symlink during commit")
		require.NoError(t, os.Remove(destination))
		require.NoError(t, os.Symlink("missing", destination))
		return false, failure
	})
	require.ErrorIs(t, err, failure)
	target, err := os.Readlink(destination)
	require.NoError(t, err)
	require.Equal(t, "missing", target)
}
