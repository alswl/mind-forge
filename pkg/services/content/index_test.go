package content

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func TestProjectIndexDistinguishesSameNamedPaths(t *testing.T) {
	for _, tc := range []struct {
		name, registered string
		live, want       []string
		added, removed   []string
	}{
		{"keep both", "a/lab, b/lab", []string{"a/lab", "b/lab"}, []string{"./a/lab", "./b/lab"}, nil, nil},
		{"reverse order", "b/lab, a/lab", []string{"a/lab", "b/lab"}, []string{"./b/lab", "./a/lab"}, nil, nil},
		{"legacy and root", "legacy/lab, ./lab", []string{"legacy/lab", "lab"}, []string{"./legacy/lab", "./lab"}, nil, nil},
		{"discover", "a/lab", []string{"a/lab", "projects/lab"}, []string{"./a/lab", "./projects/lab"}, []string{"./projects/lab"}, nil},
		{"prune", "a/lab, b/lab", []string{"b/lab"}, []string{"./b/lab"}, nil, []string{"./a/lab"}},
		{"replace", "a/lab", []string{"projects/lab"}, []string{"./projects/lab"}, []string{"./projects/lab"}, []string{"./a/lab"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			original := "schema: '1'\nprojects_dir: projects\nprojects: [" + tc.registered + "]\n"
			putContent(t, root, "minds.yaml", original)
			for _, path := range tc.live {
				config := "schema: '1'\ncontent_layout: category\n"
				if path == "legacy/lab" {
					config = "schema: '1'\n"
				}
				putContent(t, root, path+"/mind.yaml", config)
			}
			path := filepath.Join(root, "minds.yaml")
			preview, _, err := IndexProjects(root, true, time.Time{})
			require.NoError(t, err)
			raw, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, original, string(raw))
			for key, want := range map[string][]string{"added": tc.added, "removed": tc.removed} {
				var got []string
				for _, item := range preview.Details[key].([]any) {
					got = append(got, item.(model.ProjectEntry).Path)
				}
				require.Equal(t, want, got, key)
			}
			require.Equal(t, len(tc.want)-len(tc.added), preview.Details["kept_count"])
			for range 2 {
				applied, _, err := IndexProjects(root, false, time.Time{})
				require.NoError(t, err)
				if len(tc.want) > 1 {
					entries := applied.Details["added"].([]any)
					require.NotEqual(t, entries[0].(map[string]any)["identity"], entries[1].(map[string]any)["identity"])
				}
				manifest, err := store.ReadManifest(path)
				require.NoError(t, err)
				var got []string
				for _, entry := range manifest.Projects {
					got = append(got, entry.Path)
				}
				require.Equal(t, tc.want, got)
			}
		})
	}
}

func TestProjectIndexExactPathTakesPrecedenceOverLegacyName(t *testing.T) {
	manifest := model.DefaultManifest()
	manifest.Projects = []model.ProjectEntry{
		{Name: "lab", Path: "./old", CreatedAt: "original"},
		{Name: "alias", Path: "projects/lab", CreatedAt: "keep"},
	}
	changes := compareProjects(manifest, []ScannedProject{{Name: "lab", Path: "./projects/lab"}}, time.Time{})
	require.Equal(t, []model.ProjectEntry{manifest.Projects[0]}, changes.removed)
	require.Empty(t, changes.added)
	require.Equal(t, manifest.Projects[1:], reconcileProjects(manifest, changes).Projects)
}

func TestProjectIndexChecksAllConfigsBeforeWriting(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects: [projects/lab, z/lab]\n")
	putContent(t, root, "projects/lab/mind.yaml", "schema: '1'\n")
	putContent(t, root, "projects/lab/docs/new.md", "# New\n")
	putContent(t, root, "z/lab/mind.yaml", "schema: [broken\n")
	_, _, err := IndexProjects(root, false, time.Time{})
	require.ErrorContains(t, err, "z/lab/mind.yaml")
	require.NoFileExists(t, filepath.Join(root, "projects/lab/mind-index.yaml"))
}

func TestProjectIndexReportsArticlesByNormalizedProjectPath(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects:\n- a/lab\n- {name: lab, path: projects/lab, created_at: original}\n")
	putContent(t, root, "a/lab/mind.yaml", "schema: '1'\n")
	putContent(t, root, "projects/lab/mind.yaml", "schema: '1'\n")
	putContent(t, root, "projects/lab/docs/new.md", "# New\n")
	preview, _, err := IndexProjects(root, true, time.Time{})
	require.NoError(t, err)
	added := preview.Details["added"].([]any)
	require.Len(t, added, 1)
	require.Equal(t, "projects/lab", added[0].(map[string]any)["project"])
}

func TestProjectIndexPreviewsAndReconcilesOnlyAbsentDocs(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: projects\nprojects: [old, missing]\n")
	project := filepath.Join(root, "projects/old")
	putContent(t, project, "mind.yaml", "schema: '1'\n")
	putContent(t, project, "docs/new.md", "# New\n")
	putContent(t, project, "external/keep.md", "# Existing outside docs\n")
	putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n- title: Gone\n  type: blog\n  status: draft\n  article_path: docs/gone.md\n- title: Existing\n  type: blog\n  status: draft\n  article_path: external/keep.md\n  created_at: original\nterms: [] # retain exact\ncustom: {note: retained}\n")
	putContent(t, root, "projects/discovered/mind.yaml", "schema: '1'\n")
	before, _ := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
	manifest, _ := os.ReadFile(filepath.Join(root, "minds.yaml"))
	preview, warnings, err := IndexProjects(root, true, time.Time{})
	if err != nil || len(warnings) != 0 || !preview.DryRun {
		t.Fatalf("%#v %v %v", preview, warnings, err)
	}
	after, _ := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
	current, _ := os.ReadFile(filepath.Join(root, "minds.yaml"))
	if !bytes.Equal(before, after) || !bytes.Equal(manifest, current) {
		t.Fatal("project index preview wrote")
	}
	report, warnings, err := IndexProjects(root, false, time.Time{})
	if err != nil || len(warnings) != 0 || report.Kind != "project" {
		t.Fatalf("%#v %v %v", report, warnings, err)
	}
	doc, err := store.ReadIndex(filepath.Join(project, "mind-index.yaml"), false)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Value.Articles == nil || len(*doc.Value.Articles) != 2 || (*doc.Value.Articles)[0].Path != "external/keep.md" || (*doc.Value.Articles)[0].CreatedAt != "original" {
		t.Fatalf("%#v", doc.Value.Articles)
	}
	after, _ = os.ReadFile(filepath.Join(project, "mind-index.yaml"))
	if !bytes.Contains(after, []byte("terms: [] # retain exact\ncustom: {note: retained}\n")) {
		t.Fatal("unrelated sections changed")
	}
	m, err := store.ReadManifest(filepath.Join(root, "minds.yaml"))
	if err != nil || len(m.Projects) != 2 || m.Projects[0].Name != "old" || m.Projects[1].Name != "discovered" {
		t.Fatalf("%#v %v", m, err)
	}
}

func TestProjectIndexDoesNotDropLegacyEntriesWhenContainerScanFails(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "unreadable", "not a directory")
	putContent(t, root, "legacy/mind.yaml", "schema: '1'\n")
	putContent(t, root, "minds.yaml", "schema: '1'\nprojects_dir: unreadable\nprojects: [legacy]\n")
	manifestPath := filepath.Join(root, "minds.yaml")
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := IndexProjects(root, false, time.Now()); err == nil {
		t.Fatal("index accepted a non-directory projects container")
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("index scan error removed a registered legacy project")
	}
}
