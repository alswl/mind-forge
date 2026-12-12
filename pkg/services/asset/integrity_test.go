package asset

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
	"github.com/stretchr/testify/require"
)

func TestAssetIntegrityFindings(t *testing.T) {
	root := assetProject(t)
	service := fixedService()
	register := func(name string) {
		t.Helper()
		input := putAsset(t, t.TempDir(), name, "original")
		_, err := service.Add(root, root, input, AddOptions{})
		require.NoError(t, err)
	}
	for _, name := range []string{"logo.png", "unused.png", "missing.png", "modified.png"} {
		register(name)
	}
	require.NoError(t, os.Remove(filepath.Join(root, "assets/missing.png")))
	putAsset(t, root, "assets/modified.png", "changed")
	putAsset(t, root, "assets/unregistered.png", "new")
	putAsset(t, root, "docs/article.md", "![Public](../assets/logo.png)\n> [!mf-private]\n> ![Private](../assets/missing.png)\n![Modified](../assets/modified.png)\n")
	before, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	report, err := Check(t.Context(), root)
	require.NoError(t, err)
	require.Equal(t, []missingReference{{Location{"docs/article.md", 3, 14}, "assets/missing.png"}}, report.MissingReferences)
	require.Equal(t, []string{"assets/unused.png"}, report.UnusedAssets)
	require.Equal(t, []string{"assets/missing.png"}, report.MissingFiles)
	require.Equal(t, []string{"assets/unregistered.png"}, report.UnregisteredFiles)
	require.Len(t, report.HashMismatches, 1)
	require.Equal(t, "assets/modified.png", report.HashMismatches[0].Path)
	require.NotEqual(t, report.HashMismatches[0].RecordedHash, report.HashMismatches[0].CurrentHash)
	after, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	require.Equal(t, before, after)
}

const originalArticle = "---\r\ntitle: Example\r\n---\r\n![Public](../assets/old%20logo.png?x=4#crop)\r\n> [!mf-private]\r\n> ![Private](<../assets/old%20logo.png> \"keep title\")\r\n> synthetic private prose with old logo.png\r\n`![Literal](../assets/old logo.png)`\r\n![Decoy](../elsewhere/old%20logo.png)\r\n"

func renameFixture(t *testing.T) (root, project string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	project = filepath.Join(root, "projects", "lab")
	putAsset(t, project, "mind.yaml", "schema: '1'\n")
	putAsset(t, project, indexName, "schema: '1'\nterms: [] # retain\n")
	input := putAsset(t, t.TempDir(), "old logo.png", "asset bytes")
	_, err = fixedService().Add(project, project, input, AddOptions{Name: new("named")})
	require.NoError(t, err)
	putAsset(t, project, "docs/article.md", originalArticle)
	return root, project
}

func TestAssetRenamePlansAndAppliesOnlyParsedDestinations(t *testing.T) {
	root, project := renameFixture(t)
	before, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	plan, err := PlanRename(t.Context(), root, project, "named", "assets/nested/新 logo.png", false)
	require.NoError(t, err)
	require.Equal(t, "assets/old logo.png", plan.OldPath)
	require.Len(t, plan.Replacements, 2)
	require.Equal(t, Location{"docs/article.md", 4, 11}, plan.Replacements[0].Location)
	require.Equal(t, Location{"docs/article.md", 6, 15}, plan.Replacements[1].Location)
	require.Equal(t, Location{"docs/article.md", 7, 32}, plan.ManualReview[0].Location)
	findings, err := json.Marshal(plan.ManualReview)
	require.NoError(t, err)
	require.NotContains(t, string(findings), "synthetic private prose")
	after, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NoDirExists(t, filepath.Join(root, ".mind-forge"))
	require.NoError(t, fixedService().ApplyRename(context.Background(), plan))
	expected := "../assets/nested/%E6%96%B0%20logo.png"
	require.Equal(t, expected+"?x=4#crop", plan.Replacements[0].New)
	want := project + "/docs/article.md"
	raw, err := os.ReadFile(want)
	require.NoError(t, err)
	require.Equal(t, "---\r\ntitle: Example\r\n---\r\n![Public]("+expected+"?x=4#crop)\r\n> [!mf-private]\r\n> ![Private](<"+expected+"> \"keep title\")\r\n> synthetic private prose with old logo.png\r\n`![Literal](../assets/old logo.png)`\r\n![Decoy](../elsewhere/old%20logo.png)\r\n", string(raw))
	require.NoFileExists(t, filepath.Join(project, plan.OldPath))
	raw, err = os.ReadFile(filepath.Join(project, plan.NewPath))
	require.NoError(t, err)
	require.Equal(t, "asset bytes", string(raw))
	items, err := List(project, nil, nil)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, plan.NewPath, items[0].Path)
}

func TestAssetRenameRejectsStalePlanAndRestoresForcedTarget(t *testing.T) {
	root, project := renameFixture(t)
	putAsset(t, project, "assets/occupied.png", "previous target")
	_, err := PlanRename(t.Context(), root, project, "named", "assets/occupied.png", false)
	require.Error(t, err)
	plan, err := PlanRename(t.Context(), root, project, "named", "assets/occupied.png", true)
	require.NoError(t, err)
	putAsset(t, project, "docs/article.md", originalArticle+"later edit")
	require.ErrorContains(t, fixedService().ApplyRename(context.Background(), plan), "watched inventory changed")
	require.NoDirExists(t, filepath.Join(root, ".mind-forge"))
	plan, err = PlanRename(t.Context(), root, project, "named", "assets/occupied.png", true)
	require.NoError(t, err)
	before, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	fault := errors.New("index write failed")
	service := fixedService()
	service.WriteIndex = func(string, []byte) error { return fault }
	require.ErrorIs(t, service.ApplyRename(context.Background(), plan), fault)
	after, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestInterruptedAssetRenameCanResumeOrRollBack(t *testing.T) {
	for _, action := range []string{"resume", "rollback"} {
		t.Run(action, func(t *testing.T) {
			root, project := renameFixture(t)
			plan, err := PlanRename(t.Context(), root, project, "named", "assets/new.png", false)
			require.NoError(t, err)
			engine := lifecycle.Engine{Checkpoint: func(stage string) error {
				if stage == "apply:2" {
					return errors.New("interrupted rename")
				}
				return nil
			}}
			_, err = engine.Apply(root, plan.transaction)
			require.ErrorContains(t, err, "interrupted rename")
			_, err = PlanRename(t.Context(), root, project, "named", "assets/new.png", false)
			require.Error(t, err)
			_, err = (lifecycle.Engine{}).Recover(root, action == "rollback")
			require.NoError(t, err)
			actual, err := lifecycle.SnapshotFiles(root, plan.transaction.Watches)
			require.NoError(t, err)
			if action == "rollback" {
				require.Equal(t, plan.transaction.Before, actual)
			} else {
				require.Equal(t, plan.transaction.After, actual)
			}
		})
	}
}
