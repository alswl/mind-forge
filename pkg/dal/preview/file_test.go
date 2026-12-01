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

func TestWorktreeRelativeKeepsTheSuffixForSymlinkChecks(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	root := filepath.Join(parent, "repo")
	docs := filepath.Join(root, "docs")
	require.NoError(t, os.MkdirAll(docs, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(docs, "notes.md"), []byte("# Notes"), 0600))

	rootAlias := filepath.Join(parent, "alias")
	ancestorAlias := filepath.Join(parent, "ancestor")
	linkedAlias := filepath.Join(parent, "linked")
	subdirectoryAlias := filepath.Join(parent, "subdirectory")
	require.NoError(t, os.Symlink("repo", rootAlias))
	require.NoError(t, os.Symlink(docs, subdirectoryAlias))
	require.NoError(t, os.Symlink(parent, ancestorAlias))
	require.NoError(t, os.Symlink(docs, filepath.Join(root, "dir-link")))
	require.NoError(t, os.Symlink(root, filepath.Join(root, "root-link")))
	require.NoError(t, os.Symlink(filepath.Join(root, "root-link"), linkedAlias))
	require.NoError(t, os.Symlink(filepath.Join(docs, "notes.md"), filepath.Join(root, "file-link.md")))
	require.NoError(t, os.Symlink(filepath.Join(docs, "notes.md"), filepath.Join(parent, "external-file.md")))

	worktree, err := os.OpenRoot(root)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, worktree.Close()) })

	for _, tc := range []struct {
		name, input, relative string
		symlink               bool
	}{
		{"physical", filepath.Join(docs, "notes.md"), "docs/notes.md", false},
		{"root alias", filepath.Join(rootAlias, "docs/notes.md"), "docs/notes.md", false},
		{"subdirectory alias", filepath.Join(subdirectoryAlias, "notes.md"), "docs/notes.md", false},
		{"ancestor alias", filepath.Join(ancestorAlias, "repo/docs/notes.md"), "docs/notes.md", false},
		{"in-repo directory link", filepath.Join(rootAlias, "dir-link/notes.md"), "dir-link/notes.md", true},
		{"in-repo link back to root", filepath.Join(rootAlias, "root-link/docs/notes.md"), "root-link/docs/notes.md", true},
		{"in-repo file link", filepath.Join(rootAlias, "file-link.md"), "file-link.md", true},
		{"outside file link", filepath.Join(parent, "external-file.md"), "", false},
		{"outside path with shared prefix", filepath.Join(parent, "repo-other/notes.md"), "", false},
		{"external alias through an in-repo link", filepath.Join(linkedAlias, "docs/notes.md"), "root-link/docs/notes.md", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := WorktreeRelative(root, tc.input)
			require.Equal(t, tc.relative != "", ok)
			require.Equal(t, filepath.FromSlash(tc.relative), got)
			if ok {
				raw, err := ReadRegular(worktree, got)
				if tc.symlink {
					require.ErrorContains(t, err, "symbolic link")
				} else {
					require.NoError(t, err)
					require.Equal(t, "# Notes", string(raw))
				}
			}
		})
	}
}
