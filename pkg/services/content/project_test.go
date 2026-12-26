package content

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/alswl/mind-forge/pkg/dal/store"
)

func TestProjectListingsRejectEscapingRegistrations(t *testing.T) {
	for _, registered := range []string{"../external", "./alias"} {
		t.Run(registered, func(t *testing.T) {
			base := canonicalPath(t.TempDir())
			root := filepath.Join(base, "repo")
			putContent(t, root, "minds.yaml", "schema: '1'\nprojects: ["+registered+"]\n")
			putContent(t, base, "external/mind.yaml", "schema: '1'\n")
			putContent(t, base, "external/docs/foreign.md", "# Foreign\n")
			require.NoError(t, os.Symlink(filepath.Join(base, "external"), filepath.Join(root, "alias")))
			_, _, err := ListProjects(root)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
			_, err = ListArticlesRequest(root, root, nil, nil)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
		})
	}
}

func TestProjectMetadataCannotLinkIntoAnotherProject(t *testing.T) {
	for _, file := range []string{"mind.yaml", "mind-index.yaml"} {
		t.Run(file, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			putContent(t, root, "minds.yaml", "schema: '1'\nprojects: [alpha, beta]\n")
			putContent(t, root, "projects/beta/mind.yaml", "schema: '1'\n")
			putContent(t, root, "projects/beta/mind-index.yaml", "schema: '1'\narticles: [{title: Saved, article_path: docs/stale.md}]\n")
			project := filepath.Join(root, "projects/alpha")
			require.NoError(t, os.MkdirAll(project, 0o755))
			if file == "mind-index.yaml" {
				putContent(t, project, "mind.yaml", "schema: '1'\n")
			}
			require.NoError(t, os.Symlink("../beta/"+file, filepath.Join(project, file)))
			selector := "alpha"
			_, _, err := ListProjects(root)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
			_, err = ListArticlesRequest(root, root, &selector, nil)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
			_, _, err = LintProjectRequest(root, root, &selector, []string{"stale_index_entry"}, true, nil)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
			target, err := os.Readlink(filepath.Join(project, file))
			require.NoError(t, err)
			require.Equal(t, "../beta/"+file, target)
		})
	}
}

func TestProjectMutationsDistinguishSameNamedPaths(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: projects\nprojects: [a/lab, projects/lab]\n")
	for _, path := range []string{"a/lab", "projects/lab"} {
		putContent(t, root, path+"/mind.yaml", "schema: '1'\n")
	}
	check := func(want ...string) {
		t.Helper()
		manifest, err := store.ReadManifest(filepath.Join(root, "minds.yaml"))
		require.NoError(t, err)
		var got []string
		for _, entry := range manifest.Projects {
			got = append(got, entry.Path)
			require.FileExists(t, filepath.Join(root, entry.Path, "mind.yaml"))
		}
		require.Equal(t, want, got)
	}
	ops := ProjectOperations{Git: func(context.Context, string, ...string) ([]byte, []byte, error) {
		return nil, nil, nil
	}}
	_, err := RemoveProject(root, "lab", true)
	require.ErrorContains(t, err, "ambiguous")
	_, err = ops.RenameProject(t.Context(), root, "lab", "other")
	require.ErrorContains(t, err, "ambiguous")
	check("./a/lab", "./projects/lab")

	_, err = ops.RenameProject(t.Context(), root, "projects/lab", "other")
	require.NoError(t, err)
	check("./a/lab", "./projects/other")
	_, err = CreateProject(root, root, "./lab", ProjectCreateOptions{})
	require.NoError(t, err)
	check("./a/lab", "./projects/other", "./lab")
	_, err = RemoveProject(root, "./lab", false)
	require.NoError(t, err)
	check("./a/lab", "./projects/other")
}

func TestImportProjectRegistersDistinctSameNamedPath(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects: [a/lab]\n")
	putContent(t, root, "a/lab/mind.yaml", "schema: '1'\n")
	putContent(t, root, "projects/lab/sources/item.md", "# Source\n")
	_, err := ImportProject(root, filepath.Join(root, "projects/lab"), ProjectImportOptions{})
	require.NoError(t, err)
	manifest, err := store.ReadManifest(filepath.Join(root, "minds.yaml"))
	require.NoError(t, err)
	require.Len(t, manifest.Projects, 2)
	require.Equal(t, "./a/lab", manifest.Projects[0].Path)
	require.Equal(t, "./projects/lab", manifest.Projects[1].Path)
}

func TestProjectRenameRejectsDanglingDestination(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "projects: [alpha]\n")
	putContent(t, root, "projects/alpha/mind.yaml", "schema: '1'\n")
	link := filepath.Join(root, "projects/beta")
	require.NoError(t, os.Symlink("missing", link))
	ops := ProjectOperations{Git: func(context.Context, string, ...string) ([]byte, []byte, error) {
		t.Fatal("attempted to move over a dangling link")
		return nil, nil, nil
	}}
	for _, dryRun := range []bool{true, false} {
		_, err := ops.RenameProjectWithDryRun(t.Context(), root, "alpha", "beta", dryRun)
		require.Error(t, err)
		target, err := os.Readlink(link)
		require.NoError(t, err)
		require.Equal(t, "missing", target)
	}
}

func TestProjectRenameRejectsRegisteredMissingTarget(t *testing.T) {
	for _, entry := range []string{
		"beta",
		"./projects/beta/",
		"{name: previous, path: projects/beta, created_at: original, archived_at: archived}",
	} {
		t.Run(entry, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			manifest := "schema: '1'\nprojects_dir: projects\nprojects: [alpha, " + entry + "]\n"
			putContent(t, root, "minds.yaml", manifest)
			putContent(t, root, "projects/alpha/mind.yaml", "schema: '1'\n")
			called := false
			ops := ProjectOperations{Git: func(context.Context, string, ...string) ([]byte, []byte, error) {
				called = true
				return nil, nil, nil
			}}
			_, err := ops.RenameProject(t.Context(), root, "alpha", "beta")
			require.ErrorContains(t, err, "projects/beta")
			require.ErrorContains(t, err, "already registered")
			require.False(t, called)
			require.FileExists(t, filepath.Join(root, "projects/alpha/mind.yaml"))
			require.NoDirExists(t, filepath.Join(root, "projects/beta"))
			got, err := os.ReadFile(filepath.Join(root, "minds.yaml"))
			require.NoError(t, err)
			require.Equal(t, manifest, string(got))
		})
	}
}

func TestProjectRenameUsesFilesystemForUntrackedContent(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: projects\nprojects: [alpha]\n")
	putContent(t, root, "projects/alpha/mind.yaml", "schema: '1'\n")
	putContent(t, root, "projects/alpha/docs/keep.md", "# Keep\n")
	var calls []string
	ops := ProjectOperations{Git: func(_ context.Context, _ string, args ...string) ([]byte, []byte, error) {
		calls = append(calls, strings.Join(args, " "))
		return nil, nil, nil
	}}
	report, err := ops.RenameProject(context.Background(), root, "alpha", "beta")
	if err != nil || report.To != "projects/beta" || len(calls) != 2 || calls[1] != "ls-files projects/alpha" {
		t.Fatalf("untracked rename: %#v %#v (%v)", report, calls, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "projects/beta/docs/keep.md")); err != nil || string(got) != "# Keep\n" {
		t.Fatal("rename lost authored content")
	}
	if _, err := ops.RenameProject(context.Background(), root, "beta", "projects/gamma"); err == nil {
		t.Fatal("rename accepted a path as the new name")
	}
}

func TestProjectArchiveUsesGitMoveAndRemovePreviewIsReadOnly(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: projects\nprojects: [alpha]\n")
	putContent(t, root, "projects/alpha/mind.yaml", "schema: '1'\n")
	manifest, _ := os.ReadFile(filepath.Join(root, "minds.yaml"))
	path, err := RemoveProject(root, "alpha", true)
	if err != nil || path != filepath.Join(root, "projects/alpha") {
		t.Fatalf("remove preview: %s (%v)", path, err)
	}
	if current, _ := os.ReadFile(filepath.Join(root, "minds.yaml")); string(current) != string(manifest) {
		t.Fatal("remove preview rewrote manifest")
	}
	var calls []string
	ops := ProjectOperations{Git: func(_ context.Context, dir string, args ...string) ([]byte, []byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "mv" {
			return nil, nil, os.Rename(filepath.Join(dir, args[1]), filepath.Join(dir, args[2]))
		}
		return nil, nil, nil
	}}
	report, err := ops.ArchiveProject(context.Background(), root, "alpha")
	if err != nil || report.To != "_archived/alpha" || len(calls) != 2 || calls[1] != "mv projects/alpha _archived/alpha" {
		t.Fatalf("archive: %#v %#v (%v)", report, calls, err)
	}
	if _, err := os.Stat(filepath.Join(root, "_archived/alpha/mind.yaml")); err != nil {
		t.Fatal(err)
	}
	updated, err := store.ReadManifest(filepath.Join(root, "minds.yaml"))
	require.NoError(t, err)
	require.Empty(t, updated.Projects)
	if _, err := RemoveProject(root, "../outside", false); err == nil {
		t.Fatal("traversal removal accepted")
	}
}

func TestProjectImportCountsExistingSourcesAndCreatesWelcomeIndex(t *testing.T) {
	root := canonicalPath(t.TempDir())
	if _, err := InitializeRepository(root); err != nil {
		t.Fatal(err)
	}
	putContent(t, root, "projects/imported/sources/first.md", "# One\n")
	putContent(t, root, "projects/imported/sources/nested/second.txt", "Two\n")
	report, err := ImportProject(root, filepath.Join(root, "projects/imported"), ProjectImportOptions{Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || report.ArticleCount != 2 || !report.Scaffolded {
		t.Fatalf("import: %#v (%v)", report, err)
	}
	index := readProjectIndex(report.Path)
	if index.Articles == nil || len(*index.Articles) != 1 || (*index.Articles)[0].Title != "Welcome" {
		t.Fatal("legacy import index changed")
	}
	if _, err := ImportProject(root, report.Path, ProjectImportOptions{}); err == nil {
		t.Fatal("import overwrote mind.yaml without force")
	}
}

func TestCreateProjectPreviewAndScaffold(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeRepository(root); err != nil {
		t.Fatal(err)
	}
	layout := "bundle"
	clock := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	preview, err := CreateProject(root, root, "alpha", ProjectCreateOptions{Layout: &layout, DryRun: true, Now: clock})
	if err != nil || preview.Identity != "projects/alpha" || !preview.DryRun {
		t.Fatalf("preview: %#v (%v)", preview, err)
	}
	if _, err := os.Stat(filepath.Join(root, "projects/alpha")); !os.IsNotExist(err) {
		t.Fatal("preview created content")
	}
	created, err := CreateProject(root, root, "alpha", ProjectCreateOptions{Layout: &layout, Now: clock})
	if err != nil || created.Details["created_at"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("create: %#v (%v)", created, err)
	}
	config, err := ConfigFor(filepath.Join(root, "projects/alpha"))
	if err != nil || config.ContentLayout == nil || *config.ContentLayout != "bundle" {
		t.Fatalf("layout: %#v (%v)", config, err)
	}
	for _, path := range []string{"docs", "sources", "assets", "mind.yaml", "mind-index.yaml"} {
		if _, err := os.Stat(filepath.Join(root, "projects/alpha", path)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := CreateProject(root, root, "alpha", ProjectCreateOptions{}); err == nil {
		t.Fatal("nonempty existing project overwritten")
	}
	if _, err := CreateProject(root, filepath.Join(root, "projects/alpha"), "nested", ProjectCreateOptions{}); err == nil {
		t.Fatal("nested project created")
	}
	listed, _, err := ListProjects(root)
	if err != nil || len(listed) != 1 || listed[0].Name != "alpha" || listed[0].Path != "./projects/alpha" {
		t.Fatalf("list: %#v (%v)", listed, err)
	}
}

func readProjectMapping(t *testing.T, project string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(project, "mind.yaml"))
	require.NoError(t, err)
	doc, err := store.ParseYAML(raw)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, doc.DecodeMapping(&fields))
	return fields
}

func TestProjectDescriptionUpdateKeepsOneProjectMapping(t *testing.T) {
	for _, tc := range []struct{ name, raw, schema string }{
		{"explicit sibling key", "schema: '1'\n? owner\n: archive\nproject: {name: lab}\n", "schema"},
		{"flow without schema", "{owner: archive, project: {name: lab}}\n", "schema_version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			putContent(t, root, "minds.yaml", "schema: '1'\nprojects: [projects/lab]\n")
			project := filepath.Join(root, "projects/lab")
			putContent(t, project, "mind.yaml", tc.raw)
			description := "updated"
			_, err := UpdateProject(root, "lab", &description, false, false)
			require.NoError(t, err)
			fields := readProjectMapping(t, project)
			require.Equal(t, "archive", fields["owner"])
			require.Equal(t, "1", fields[tc.schema])
			require.Equal(t, map[string]any{"name": "lab", "description": description}, fields["project"])
		})
	}
}

func TestProjectDescriptionUpdateRejectsUnrenderableMapping(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects: [projects/lab]\n")
	raw := "{schema: '1', owner: &loop [*loop], project: {name: lab}}\n"
	putContent(t, root, "projects/lab/mind.yaml", raw)
	description := "updated"
	_, err := UpdateProject(root, "lab", &description, false, false)
	require.ErrorContains(t, err, "recursive YAML alias")
	got, err := os.ReadFile(filepath.Join(root, "projects/lab/mind.yaml"))
	require.NoError(t, err)
	require.Equal(t, raw, string(got))
}

func TestProjectDescriptionUpdatePreservesUnrelatedConfig(t *testing.T) {
	root := t.TempDir()
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: projects\nprojects: [alpha]\n")
	raw := "# header\nschema: '1'\nproject:\n  name: alpha\n  description: before\n  extra: retained\nopaque: {literal: [1, 2]} # keep exactly\n"
	putContent(t, root, "projects/alpha/mind.yaml", raw)
	description := "after"
	if _, err := UpdateProject(root, "alpha", &description, false, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "projects/alpha/mind.yaml")
	if got, _ := os.ReadFile(path); string(got) != raw {
		t.Fatal("update preview rewrote config")
	}
	result, err := UpdateProject(root, "alpha", &description, false, false)
	if err != nil || result.Identity != "alpha" {
		t.Fatalf("update: %#v (%v)", result, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "opaque: {literal: [1, 2]} # keep exactly") || !strings.Contains(string(got), "extra: retained") {
		t.Fatalf("update lost unrelated config: %s", got)
	}
	config, err := ConfigFor(filepath.Dir(path))
	if err != nil || config.Project.Description == nil || *config.Project.Description != "after" {
		t.Fatalf("description: %#v (%v)", config, err)
	}
	if _, err := UpdateProject(root, "alpha", nil, false, false); err == nil {
		t.Fatal("empty update accepted")
	}
	if _, err := UpdateProject(root, "alpha", &description, true, false); err == nil {
		t.Fatal("conflicting update accepted")
	}
}

func TestProjectMutationsRefuseOutsideAndRepositoryRoot(t *testing.T) {
	parent := canonicalPath(t.TempDir())
	root := filepath.Join(parent, "repo")
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: '.'\nprojects: []\n")
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, parent, "outside/mind.yaml", "schema: '1'\nproject: {name: outside, description: keep}\n")
	description := "changed"
	if _, err := UpdateProject(root, "../outside", &description, false, false); err == nil {
		t.Fatal("update escaped the repo boundary")
	}
	if _, err := RemoveProject(root, ".", false); err == nil {
		t.Fatal("removal accepted the repository root")
	}
	if raw, err := os.ReadFile(filepath.Join(parent, "outside/mind.yaml")); err != nil || !strings.Contains(string(raw), "description: keep") {
		t.Fatal("outside configuration changed")
	}
	if _, err := os.Stat(filepath.Join(root, "minds.yaml")); err != nil {
		t.Fatal("repository manifest removed")
	}
}
