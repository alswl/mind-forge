package deck

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func TestDeckPublicationRejectsAliasesAndChangedTarget(t *testing.T) {
	project := t.TempDir()
	relative := "build/decks/target.html"
	target := filepath.Join(project, relative)
	root, err := os.OpenRoot(project)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, root.Close()) })
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	asset := filepath.Join(project, "asset.png")
	require.NoError(t, os.WriteFile(asset, []byte("asset"), 0o600))
	require.NoError(t, os.Symlink(asset, target))
	_, err = inspectTarget(root, relative)
	require.ErrorContains(t, err, "symlinks are not supported")
	require.NoError(t, os.Remove(target))
	require.NoError(t, os.Link(asset, target))
	_, err = inspectTarget(root, relative)
	require.ErrorContains(t, err, "one hard link")
	require.NoError(t, os.Remove(target))

	before, err := inspectTarget(root, relative)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(target, []byte("racing build"), 0o600))
	_, err = publishDeck(t.Context(), root, relative, before, []byte("new"))
	var failure *output.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "write_locked", failure.Kind)
	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "racing build", string(raw))
	raw, err = os.ReadFile(asset)
	require.NoError(t, err)
	require.Equal(t, "asset", string(raw))
}

func TestDeckPublicationFailureAndDurabilityWarning(t *testing.T) {
	disk := errors.New("synthetic disk error")
	for _, test := range []struct {
		name                 string
		writeErr, syncDirErr error
		cancel               bool
		want                 string
	}{
		{name: "write failure", writeErr: disk, want: "previous"},
		{name: "cancel before rename", cancel: true, want: "previous"},
		{name: "directory sync after rename", syncDirErr: disk, want: "new"},
	} {
		t.Run(test.name, func(t *testing.T) {
			project := t.TempDir()
			relative := "build/decks/target.html"
			target := filepath.Join(project, relative)
			require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
			require.NoError(t, os.WriteFile(target, []byte("previous"), 0o600))
			root, err := os.OpenRoot(project)
			require.NoError(t, err)
			defer root.Close()
			dir, err := root.OpenRoot(filepath.Dir(relative))
			require.NoError(t, err)
			defer dir.Close()
			before, err := inspectTarget(root, relative)
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			base := &publication{ctx: ctx, root: root, dir: dir, relative: relative, previous: before}
			fs := testPublication{publication: base, writeErr: test.writeErr, syncDirErr: test.syncDirErr}
			if test.cancel {
				fs.afterSync = cancel
			}
			warning, err := writeDeck(fs, relative, []byte("new"))
			switch {
			case test.cancel:
				require.ErrorIs(t, err, context.Canceled)
			case test.writeErr != nil:
				require.ErrorIs(t, err, test.writeErr)
			case test.syncDirErr != nil:
				require.NoError(t, err)
				require.Contains(t, warning, "published "+relative)
				require.Contains(t, warning, test.syncDirErr.Error())
			}
			raw, readErr := os.ReadFile(target)
			require.NoError(t, readErr)
			require.Equal(t, test.want, string(raw))
			entries, readErr := os.ReadDir(filepath.Dir(target))
			require.NoError(t, readErr)
			require.Len(t, entries, 1)
		})
	}
}

type testPublication struct {
	*publication
	writeErr, syncDirErr error
	afterSync            func()
}

func (p testPublication) CreateTemp(dir, pattern string) (store.AtomicFile, error) {
	file, err := p.publication.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return testDeckFile{AtomicFile: file, writeErr: p.writeErr, afterSync: p.afterSync}, nil
}

func (p testPublication) SyncDir(name string) error {
	if p.syncDirErr != nil {
		return p.syncDirErr
	}
	return p.publication.SyncDir(name)
}

type testDeckFile struct {
	store.AtomicFile
	writeErr  error
	afterSync func()
}

func (file testDeckFile) Write(data []byte) (int, error) {
	if file.writeErr != nil {
		return 0, file.writeErr
	}
	return file.AtomicFile.Write(data)
}

func (file testDeckFile) Sync() error {
	err := file.AtomicFile.Sync()
	if err == nil && file.afterSync != nil {
		file.afterSync()
	}
	return err
}
