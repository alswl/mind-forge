package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/task"
	"github.com/stretchr/testify/require"
)

func TestBuildOutputProtectsOtherArticle(t *testing.T) {
	for _, kind := range []string{"leaf", "parent", "regular", "directory", "explicit", "hardlink"} {
		for _, dry := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "/execute", true: "/dry-run"}[dry], func(t *testing.T) {
				root := buildTestRoot(t)
				config := "schema: '1'\n"
				index := "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n- title: Other\n  article_path: docs/other.md\n"
				if kind == "regular" {
					index = "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n- title: Other\n  article_path: outputs/note.md\n"
				}
				if kind == "directory" {
					config += "build:\n  articles:\n    other: {article_dir: outputs}\n"
				}
				putBuildFile(t, root, "mind.yaml", config)
				putBuildFile(t, root, "mind-index.yaml", index)
				putBuildFile(t, root, "docs/note.md", "# Note\nSynthetic note.\n")
				other := putBuildFile(t, root, "docs/other.md", "# Other\nSynthetic other.\n")
				target := filepath.Join(root, "outputs/note.md")
				switch kind {
				case "leaf":
					require.NoError(t, os.MkdirAll(filepath.Dir(target), 0755))
					require.NoError(t, os.Symlink("../docs/other.md", target))
				case "parent":
					require.NoError(t, os.Symlink("docs", filepath.Join(root, "outputs")))
					other = filepath.Join(root, "docs/note.md")
					putBuildFile(t, root, "docs/input.md", "# Input\n")

				case "regular", "directory":
					other = putBuildFile(t, root, "outputs/note.md", "# Other\nSynthetic other.\n")
				case "hardlink":
					require.NoError(t, os.MkdirAll(filepath.Dir(target), 0755))
					require.NoError(t, os.Link(other, target))
				}
				before, err := os.ReadFile(other)
				require.NoError(t, err)
				opts := Options{DryRun: dry}
				if kind == "explicit" {
					opts.Out = &other
				}
				if kind == "parent" {
					src := filepath.Join(root, "docs/input.md")
					opts.Source = &src
				}
				_, err = Prepare(root, root, "note", opts)
				require.Error(t, err)
				after, err := os.ReadFile(other)
				require.NoError(t, err)
				require.Equal(t, before, after)
			})
		}
	}
}

func TestBuildOutputAllowsRebuildAndSafeExplicitSymlink(t *testing.T) {
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", "schema: '1'\n")
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n")
	putBuildFile(t, root, "docs/note.md", "# Note\nSynthetic note.\n")
	for range 2 {
		p, err := Prepare(root, root, "note", Options{})
		require.NoError(t, err)
		_, _, err = p.Execute(root, nil)
		require.NoError(t, err)
	}
	safe := putBuildFile(t, root, "generated/safe.md", "previous artifact")
	alias := filepath.Join(root, "alias")
	require.NoError(t, os.Symlink("generated", alias))
	out := filepath.Join(alias, "safe.md")
	p, err := Prepare(root, root, "note", Options{Out: &out})
	require.NoError(t, err)
	_, _, err = p.Execute(root, nil)
	require.NoError(t, err)
	body, err := os.ReadFile(safe)
	require.NoError(t, err)
	require.Contains(t, string(body), "Synthetic note.")
}

func TestBuildOutputRechecksBeforeSideEffects(t *testing.T) {
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", "schema: '1'\n")
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n- title: Other\n  article_path: docs/other.md\n")
	putBuildFile(t, root, "docs/note.md", "# Note\n")
	other := putBuildFile(t, root, "docs/other.md", "# Other\n")
	p, err := Prepare(root, root, "note", Options{})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "outputs"), 0755))
	require.NoError(t, os.Symlink(other, p.Plan.OutputPath))
	called := false
	_, _, err = p.Execute(root, func(string, string, string) error { called = true; return nil })
	require.Error(t, err)
	require.False(t, called)
	body, err := os.ReadFile(other)
	require.NoError(t, err)
	require.Equal(t, "# Other\n", string(body))
}

func TestBuildOutputProtectsUnindexedAndConfinesDefault(t *testing.T) {
	for _, kind := range []string{"unindexed", "custom-articles", "other-content", "other-project", "parent"} {
		for _, dry := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "/execute", true: "/dry-run"}[dry], func(t *testing.T) {
				root := buildTestRoot(t)
				config := "schema: '1'\n"
				articleDir := "docs"
				if kind == "custom-articles" {
					config += "layout:\n  articles: authored\n"
					articleDir = "authored"
				}
				putBuildFile(t, root, "mind.yaml", config)
				putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: A\n  article_path: "+articleDir+"/a.md\n")
				putBuildFile(t, root, articleDir+"/a.md", "# A\nSynthetic A.\n")
				victim := putBuildFile(t, root, articleDir+"/b.md", "# B\nUnindexed synthetic B.\n")
				switch kind {
				case "other-content":
					victim = putBuildFile(t, root, "notes/b.md", "# B\nOther content.\n")
				case "other-project":
					victim = putBuildFile(t, buildTestRoot(t), "outputs/a.md", "# B\nOther project.\n")
				case "parent":
					victim = putBuildFile(t, root, "notes/a.md", "# B\nParent target.\n")
				}
				if kind == "parent" {
					require.NoError(t, os.Symlink("notes", filepath.Join(root, "outputs")))
				} else {
					require.NoError(t, os.MkdirAll(filepath.Join(root, "outputs"), 0755))
					require.NoError(t, os.Symlink(victim, filepath.Join(root, "outputs/a.md")))
				}
				before, err := os.ReadFile(victim)
				require.NoError(t, err)
				_, err = Prepare(root, root, "a", Options{DryRun: dry})
				require.Error(t, err)
				after, err := os.ReadFile(victim)
				require.NoError(t, err)
				require.Equal(t, before, after)
				// Explicit outputs remain flexible, but cannot overwrite author inputs.
				if kind == "unindexed" || kind == "custom-articles" {
					_, err = Prepare(root, root, "a", Options{Out: &victim, DryRun: dry})
					require.Error(t, err)
				}
			})
		}
	}
}

func TestBuildOutputCustomDirectoryAndProjectAlias(t *testing.T) {
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", "schema: '1'\nlayout:\n  build_output: generated/custom\n")
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: A\n  article_path: docs/a.md\n")
	putBuildFile(t, root, "docs/a.md", "# A\nSynthetic A.\n")
	alias := filepath.Join(buildTestRoot(t), "project-alias")
	require.NoError(t, os.Symlink(root, alias))
	for range 2 {
		p, err := Prepare(alias, alias, "a", Options{})
		require.NoError(t, err)
		_, _, err = p.Execute(alias, nil)
		require.NoError(t, err)
	}
	// Symlinks within the generated directory are legitimate artifact aliases.
	actual := putBuildFile(t, root, "generated/custom/actual.md", "old artifact")
	require.NoError(t, os.Remove(filepath.Join(root, "generated/custom/a.md")))
	require.NoError(t, os.Symlink("actual.md", filepath.Join(root, "generated/custom/a.md")))
	p, err := Prepare(alias, alias, "a", Options{})
	require.NoError(t, err)
	_, _, err = p.Execute(alias, nil)
	require.NoError(t, err)
	body, err := os.ReadFile(actual)
	require.NoError(t, err)
	require.Contains(t, string(body), "Synthetic A.")
}

func TestBuildOutputProtectsUnindexedExplicit(t *testing.T) {
	for _, dry := range []bool{false, true} {
		root := buildTestRoot(t)
		putBuildFile(t, root, "mind.yaml", "schema: '1'\nlayout:\n  articles: authored\n")
		putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: A\n  article_path: authored/a.md\n")
		putBuildFile(t, root, "authored/a.md", "# A\n")
		victim := putBuildFile(t, root, "authored/unindexed.md", "# Unindexed\n")
		_, err := Prepare(root, root, "a", Options{Out: &victim, DryRun: dry})
		require.Error(t, err)
	}
}

// Switching a parent leaves the final entry a regular file, so the atomic
// writer cannot substitute for either execution-time output validation.
func TestBuildOutputChecksBeforeRenderingAfterParentSwitch(t *testing.T) {
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", "schema: '1'\n")
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n- title: Other\n  article_path: docs/other/\n")
	putBuildFile(t, root, "docs/note.md", "# Note\nSynthetic source.\n")
	victim := putBuildFile(t, root, "docs/other/note.md", "# Other\nSynthetic author text.\n")
	putBuildFile(t, root, "outputs/note.md", "Previous artifact.\n")
	var stages []task.Stage
	ctx := task.WithObserver(context.Background(), func(stage task.Stage) { stages = append(stages, stage) })
	p, err := Prepare(root, root, "note", Options{Context: ctx})
	require.NoError(t, err)
	stages = nil
	require.NoError(t, os.Rename(filepath.Join(root, "outputs"), filepath.Join(root, "saved-outputs")))
	require.NoError(t, os.Symlink("docs/other", filepath.Join(root, "outputs")))
	_, _, err = p.Execute(root, nil)
	require.Error(t, err)
	// The later guard also rejects this path, but only the first guard prevents
	// rendering and entry into the writing stage.
	require.Empty(t, stages)
	body, err := os.ReadFile(victim)
	require.NoError(t, err)
	require.Equal(t, "# Other\nSynthetic author text.\n", string(body))
	artifact, err := os.ReadFile(filepath.Join(root, "saved-outputs/note.md"))
	require.NoError(t, err)
	require.Equal(t, "Previous artifact.\n", string(artifact))
}

func TestBuildOutputChecksAfterRenderingBeforeWriteOnParentSwitch(t *testing.T) {
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", "schema: '1'\n")
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Note\n  article_path: docs/note.md\n- title: Other\n  article_path: docs/other/\n")
	putBuildFile(t, root, "docs/note.md", "# Note\nSynthetic source.\n")
	victim := putBuildFile(t, root, "docs/other/note.md", "# Other\nSynthetic author text.\n")
	putBuildFile(t, root, "outputs/note.md", "Previous artifact.\n")
	var stages []task.Stage
	switched := false
	ctx := task.WithObserver(context.Background(), func(stage task.Stage) {
		stages = append(stages, stage)
		if stage.Operation == "build" && stage.Name == "writing output" {
			require.False(t, switched)
			require.NoError(t, os.Rename(filepath.Join(root, "outputs"), filepath.Join(root, "saved-outputs")))
			require.NoError(t, os.Symlink("docs/other", filepath.Join(root, "outputs")))
			switched = true
		}
	})
	p, err := Prepare(root, root, "note", Options{Context: ctx})
	require.NoError(t, err)
	stages = nil
	_, _, executeErr := p.Execute(root, nil)
	require.True(t, switched)
	require.Equal(t, []task.Stage{{Operation: "build", Name: "assembling content"}, {Operation: "build", Name: "writing output"}}, stages)
	body, err := os.ReadFile(victim)
	require.NoError(t, err)
	require.Equal(t, "# Other\nSynthetic author text.\n", string(body))
	require.Error(t, executeErr)
	artifact, err := os.ReadFile(filepath.Join(root, "saved-outputs/note.md"))
	require.NoError(t, err)
	require.Equal(t, "Previous artifact.\n", string(artifact))
}
