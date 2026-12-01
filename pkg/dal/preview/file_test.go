package preview

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenRegularRejectsSymlinksAndDirectories(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "real.md"), []byte("disk"), 0600))
	require.NoError(t, os.Symlink("real.md", filepath.Join(dir, "linked.md")))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder.md"), 0700))
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, root.Close()) })
	raw, err := ReadRegular(root, "real.md")
	require.NoError(t, err)
	require.Equal(t, "disk", string(raw))
	for _, path := range []string{"linked.md", "folder.md", "../outside.md", ".git/config"} {
		_, err := ReadRegular(root, path)
		require.Error(t, err)
	}
}
