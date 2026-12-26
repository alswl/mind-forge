package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/require"
)

func TestProjectDetectionDoesNotAdoptAnotherRepo(t *testing.T) {
	root, other := canonical(t.TempDir()), canonical(t.TempDir())
	project := filepath.Join(other, "projects", "lab")
	require.NoError(t, os.MkdirAll(filepath.Join(project, "docs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(project, "mind.yaml"), nil, 0o644))

	_, err := ResolveProject(root, nil, filepath.Join(project, "docs"), false)
	require.ErrorContains(t, err, "could not detect current project")
}

func TestProjectNameIgnoresOutOfRepoCWDMatches(t *testing.T) {
	root, other := canonical(t.TempDir()), canonical(t.TempDir())
	for _, dir := range []string{filepath.Join(root, "projects", "lab"), filepath.Join(other, "lab"), filepath.Join(other, "extra")} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "mind.yaml"), nil, 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [lab]\n"), 0o644))
	local := filepath.Join(root, "projects", "lab")
	for _, name := range []string{"lab", local} {
		got, err := ResolveProject(root, &name, other, false)
		require.NoError(t, err)
		require.Equal(t, local, got)
	}
	extra := "extra"
	_, err := ResolveProject(root, &extra, other, false)
	require.ErrorContains(t, err, "not found")
	got, err := ResolveProject(root, &extra, other, true)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "projects", "extra"), got)
}

func TestProjectNameRejectsEscapingRegisteredAndDefaultPaths(t *testing.T) {
	root, other := canonical(t.TempDir()), canonical(t.TempDir())
	require.NoError(t, os.WriteFile(filepath.Join(other, "mind.yaml"), nil, 0o644))
	require.NoError(t, os.Symlink(other, filepath.Join(root, "elsewhere")))
	require.NoError(t, os.Mkdir(filepath.Join(root, "projects"), 0o755))
	require.NoError(t, os.Symlink(other, filepath.Join(root, "projects", "outside")))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [./elsewhere]\n"), 0o644))
	for _, name := range []string{"elsewhere", "outside"} {
		for _, allowMissing := range []bool{false, true} {
			got, err := ResolveProject(root, &name, root, allowMissing)
			require.ErrorIs(t, err, store.ErrOutsideBoundary, "selected %q", got)
		}
	}
}

func TestProjectSelectionRequiresUniqueRegisteredName(t *testing.T) {
	root := canonical(t.TempDir())
	for _, name := range []string{"a/lab", "b/lab"} {
		project := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(project, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(project, "mind.yaml"), nil, 0o644))
	}
	for _, projects := range []string{"a/lab, b/lab", "b/lab, a/lab"} {
		t.Run(projects, func(t *testing.T) {
			require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: ["+projects+"]\n"), 0o644))
			for _, name := range []string{"a/lab", "b/lab"} {
				got, err := ResolveProject(root, &name, root, false)
				require.NoError(t, err)
				require.Equal(t, filepath.Join(root, name), got)
			}
			short := "lab"
			for _, allowMissing := range []bool{false, true} {
				got, err := ResolveProject(root, &short, root, allowMissing)
				var failure *outcome.Error
				require.ErrorAs(t, err, &failure, "selected %q", got)
				require.Equal(t, "usage", failure.Kind)
				require.ErrorContains(t, err, "ambiguous")
				require.NotNil(t, failure.Hint)
				require.NotNil(t, failure.Candidates)
				require.Equal(t, []string{"a/lab", "b/lab"}, *failure.Candidates)
			}
		})
	}
}

func TestProjectNameAlsoChecksUnindexedDefaultPath(t *testing.T) {
	root := canonical(t.TempDir())
	for _, path := range []string{"a/lab", "projects/lab"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, path), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, path, "mind.yaml"), nil, 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [a/lab]\n"), 0o644))
	name := "lab"
	_, err := ResolveProject(root, &name, root, false)
	require.ErrorContains(t, err, "ambiguous")
	require.ErrorContains(t, err, "projects/lab")
}

func TestProjectDetectionUsesCurrentPathBeforeRegisteredShortNames(t *testing.T) {
	root := canonical(t.TempDir())
	current := filepath.Join(root, "lab")
	require.NoError(t, os.MkdirAll(filepath.Join(current, "docs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(current, "mind.yaml"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [other/lab, ./lab]\n"), 0o644))
	got, err := ResolveProject(root, nil, filepath.Join(current, "docs"), false)
	require.NoError(t, err)
	require.Equal(t, current, got)
	name := "lab"
	_, err = ResolveProject(root, &name, root, false)
	var failure *outcome.Error
	require.ErrorAs(t, err, &failure)
	require.NotNil(t, failure.Candidates)
	require.Equal(t, []string{"./lab", "other/lab"}, *failure.Candidates)
}

func TestProjectSelectionCountsDistinctPathsAcrossAliases(t *testing.T) {
	root := canonical(t.TempDir())
	project := filepath.Join(root, "a", "lab")
	require.NoError(t, os.MkdirAll(project, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(project, "mind.yaml"), nil, 0o644))
	manifest := "projects:\n- a/lab\n- {name: sample, path: ./a/lab, created_at: '2026-01-01T00:00:00Z'}\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte(manifest), 0o644))
	for _, name := range []string{"lab", "sample"} {
		got, err := ResolveProject(root, &name, filepath.Dir(project), false)
		require.NoError(t, err)
		require.Equal(t, project, got)
	}
}

func TestProjectSelectionAmbiguityPathsAndLazyCreation(t *testing.T) {
	root := t.TempDir()
	root = canonical(root)
	cwd := filepath.Join(root, "work")
	for _, path := range []string{filepath.Join(root, "projects", "example"), filepath.Join(cwd, "example")} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "mind.yaml"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [example]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	selector := "example"
	if _, err := ResolveProject(root, &selector, cwd, false); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous name selected: %v", err)
	}
	selector = "./example"
	if path, err := ResolveProject(root, &selector, cwd, false); err != nil || path != filepath.Join(cwd, "example") {
		t.Fatalf("cwd path: %s (%v)", path, err)
	}
	selector = "../projects/example"
	if _, err := ResolveProject(root, &selector, cwd, false); err == nil || !strings.Contains(err.Error(), "contains '..'") {
		t.Fatalf("traversal accepted: %v", err)
	}
	selector = "missing"
	if _, err := ResolveProject(root, &selector, cwd, false); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing project selected: %v", err)
	}
	if path, err := ResolveProject(root, &selector, cwd, true); err != nil || path != filepath.Join(root, "projects", "missing") {
		t.Fatalf("lazy creation candidate: %s (%v)", path, err)
	}
	if path, err := ResolveProject(root, nil, filepath.Join(cwd, "example"), false); err != nil || path != filepath.Join(cwd, "example") {
		t.Fatalf("current project: %s (%v)", path, err)
	}
	if _, err := os.Stat(filepath.Join(root, "projects", "missing")); !os.IsNotExist(err) {
		t.Fatal("resolving a new project created it")
	}
}
