package build

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFilePreviewProtectsOriginalAndCurrentSourceDuringFailedRebuild(t *testing.T) {
	dir := t.TempDir()
	putBuildFile(t, dir, "note.md", "# Public page\n\n[Old alias](old.txt)\n\n[New alias](new.txt)\n\n[Public asset](asset.txt)\n")
	putBuildFile(t, dir, "asset.txt", "public asset")
	build, err := NewFileBuild(dir, "note.md", nil)
	require.NoError(t, err)
	require.NoError(t, os.Link(build.Source, filepath.Join(dir, "old.txt")))

	page, err := build.Preview(context.Background(), false)
	require.NoError(t, err)
	ids := make(map[string]string)
	for id, path := range page.references {
		ids[filepath.Base(path)] = id
	}
	require.Contains(t, ids, "old.txt")
	require.Contains(t, ids, "new.txt")
	require.Contains(t, ids, "asset.txt")

	staged := filepath.Join(dir, "editor.tmp")
	require.NoError(t, os.WriteFile(staged, []byte{0xff}, 0600))
	require.NoError(t, os.Link(staged, filepath.Join(dir, "new.txt")))
	require.NoError(t, os.Rename(staged, build.Source))
	_, err = build.Preview(context.Background(), false)
	require.ErrorContains(t, err, "valid UTF-8")

	for _, name := range []string{"old.txt", "new.txt"} {
		file, err := page.OpenResource(ids[name])
		if file != nil {
			require.NoError(t, file.Close())
		}
		require.ErrorIs(t, err, fs.ErrPermission, name)
	}
	checkPublicAsset := func() {
		t.Helper()
		file, err := page.OpenResource(ids["asset.txt"])
		require.NoError(t, err)
		defer file.Close()
		raw, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, "public asset", string(raw))
	}
	checkPublicAsset()
	require.NoError(t, os.Remove(build.Source))
	checkPublicAsset()
}
