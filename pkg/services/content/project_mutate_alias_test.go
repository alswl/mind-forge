package content

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectMutationsRejectDirectoryAliases(t *testing.T) {
	for _, selector := range []string{"other", "projects/other", "./projects/other", "linked/lab", "./reflink/projects/lab", "absolute-reflink", "external-reflink"} {
		for _, operation := range []string{"remove", "remove-preview", "rename", "rename-preview", "archive", "missing"} {
			t.Run(selector+"/"+operation, func(t *testing.T) {
				selector := selector
				root, err := filepath.EvalSymlinks(t.TempDir())
				require.NoError(t, err)
				require.NoError(t, os.Symlink(".", filepath.Join(root, "reflink")))
				if selector == "absolute-reflink" {
					selector = filepath.Join(root, "reflink", "projects", "lab")
				}
				if selector == "external-reflink" {
					alias := filepath.Join(t.TempDir(), "repo")
					require.NoError(t, os.Symlink(root, alias))
					selector = filepath.Join(alias, "reflink", "projects", "lab")
				}
				lab := filepath.Join(root, "projects", "lab")
				require.NoError(t, os.MkdirAll(lab, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(lab, "mind.yaml"), []byte("schema: '1'\n"), 0o644))
				require.NoError(t, os.WriteFile(filepath.Join(lab, "keep"), []byte("synthetic"), 0o644))
				require.NoError(t, os.Symlink("lab", filepath.Join(root, "projects", "other")))
				require.NoError(t, os.Symlink("projects", filepath.Join(root, "linked")))
				manifest := []byte("schema: '1'\nprojects_dir: projects\nprojects: [projects/lab, projects/other]\n")
				require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), manifest, 0o644))
				calls := 0
				ops := ProjectOperations{CWD: root, Git: func(context.Context, string, ...string) ([]byte, []byte, error) { calls++; return nil, nil, nil }}
				switch operation {
				case "remove", "remove-preview":
					_, err = ops.RemoveProject(root, selector, operation == "remove-preview")
				case "rename", "rename-preview":
					_, err = ops.RenameProjectWithDryRun(context.Background(), root, selector, "new", operation == "rename-preview")
				case "archive":
					_, err = ops.ArchiveProject(context.Background(), root, selector)
				case "missing":
					_, err = ops.ProjectTargetMissing(root, selector)
				}
				require.ErrorContains(t, err, "symbolic link alias")
				require.Zero(t, calls)
				data, err := os.ReadFile(filepath.Join(lab, "keep"))
				require.NoError(t, err)
				require.Equal(t, "synthetic", string(data))
				data, err = os.ReadFile(filepath.Join(root, "minds.yaml"))
				require.NoError(t, err)
				require.Equal(t, manifest, data)
				_, err = os.Lstat(filepath.Join(root, "_archived"))
				require.True(t, os.IsNotExist(err))
			})
		}
	}
}

func TestProjectMutationAllowsRepositoryRootAlias(t *testing.T) {
	root := t.TempDir()
	lab := filepath.Join(root, "projects", "lab")
	require.NoError(t, os.MkdirAll(lab, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(lab, "mind.yaml"), []byte("schema: '1'\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [projects/lab]\n"), 0o644))
	alias := filepath.Join(t.TempDir(), "repo")
	require.NoError(t, os.Symlink(root, alias))
	realRoot, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)
	ops := ProjectOperations{CWD: alias}
	_, err = ops.RemoveProject(realRoot, filepath.Join(alias, "projects", "lab"), true)
	require.NoError(t, err)
	_, err = ops.RemoveProject(realRoot, "projects/lab", true)
	require.NoError(t, err)
	_, err = ops.RemoveProject(alias, "projects/lab", true)
	require.NoError(t, err)
	_, err = ops.RemoveProject(alias, "lab", false)
	require.NoError(t, err)
	_, err = os.Stat(lab)
	require.True(t, os.IsNotExist(err))
}

func TestProjectMutationDuplicateNamesRequireExplicitPath(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, path := range []string{"a/lab", "b/lab"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, path), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, path, "mind.yaml"), nil, 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [a/lab, b/lab]\n"), 0o644))
	ops := ProjectOperations{CWD: root}
	_, err = ops.RemoveProject(root, "lab", false)
	require.ErrorContains(t, err, "ambiguous")
	_, err = ops.RemoveProject(root, "a/lab", false)
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(root, "b/lab", "mind.yaml"))
	require.NoError(t, err)
}

func TestProjectMutationRejectsCWDNameAlias(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, path := range []string{"projects/lab", "projects/other", "work"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, path), 0o755))
	}
	for _, name := range []string{"lab", "other"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "projects", name, "mind.yaml"), nil, 0o644))
	}
	require.NoError(t, os.Symlink("../projects/other", filepath.Join(root, "work", "lab")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [projects/lab, projects/other]\n"), 0o644))
	_, err = (ProjectOperations{CWD: filepath.Join(root, "work")}).RemoveProject(root, "lab", false)
	require.ErrorContains(t, err, "symbolic link alias")
	for _, name := range []string{"lab", "other"} {
		_, err = os.Stat(filepath.Join(root, "projects", name, "mind.yaml"))
		require.NoError(t, err)
	}
}
