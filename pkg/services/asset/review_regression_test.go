package asset

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
	"github.com/stretchr/testify/require"
)

func TestRenameMissingSourceWithRegisteredTarget(t *testing.T) {
	root, project := renameFixture(t)
	require.NoError(t, os.Remove(filepath.Join(project, "assets/old logo.png")))
	putAsset(t, project, indexName, "schema: '1'\nassets:\n  named: {name: named, path: 'assets/old logo.png'}\n  occupied: {name: occupied, path: assets/new.png, credit: retain}\n")
	before, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	_, err = PlanRename(t.Context(), root, project, "named", "assets/new.png", true)
	require.Error(t, err)
	require.Error(t, (Service{}).Rename(project, "named", "assets/new.png", true))
	after, err := lifecycle.SnapshotFiles(root, []string{"."})
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NoDirExists(t, filepath.Join(project, ".mind-forge"))
}

func TestRenamePreservesOpaqueAssetYAML(t *testing.T) {
	root, project := renameFixture(t)
	putAsset(t, project, indexName, "schema: '1'\nassets:\n  named: {name: named, path: 'assets/old logo.png', credit: author}\n  unmoved: {name: unmoved, path: assets/unmoved.png, credit: other}\n")
	plan, err := PlanRename(t.Context(), root, project, "named", "assets/new.png", false)
	require.NoError(t, err)
	require.NoError(t, (Service{}).ApplyRename(t.Context(), plan))
	raw, err := os.ReadFile(filepath.Join(project, indexName))
	require.NoError(t, err)
	require.Contains(t, string(raw), "credit: author")
	require.Contains(t, string(raw), "credit: other")
}

func TestRenameReappliesAfterExternalRestore(t *testing.T) {
	root, project := renameFixture(t)
	plan, err := PlanRename(t.Context(), root, project, "named", "assets/new.png", false)
	require.NoError(t, err)
	service := Service{}
	require.NoError(t, service.ApplyRename(context.Background(), plan))
	for name, entry := range plan.transaction.Before {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), entry.Bytes, os.FileMode(entry.Mode)))
	}
	require.NoError(t, os.Remove(filepath.Join(project, "assets/new.png")))
	retry, err := PlanRename(t.Context(), root, project, "named", "assets/new.png", false)
	require.NoError(t, err)
	require.Equal(t, plan.transaction.Digest, retry.transaction.Digest)
	require.NoError(t, service.ApplyRename(t.Context(), retry))
	require.FileExists(t, filepath.Join(project, "assets/new.png"))
	require.NoFileExists(t, filepath.Join(project, "assets/old logo.png"))
}

func TestRenameManualReviewFindsUnicodeAndEncodedMentions(t *testing.T) {
	for _, tc := range []struct{ old, line string }{
		{"logo.png", "> 私有：logo.png。再看 logo.png。"},
		{"old logo.png", `> <img src="../assets/old%20logo.png" alt="synthetic private prose"> <img src="../assets/old%20logo.png">`},
	} {
		t.Run(tc.old, func(t *testing.T) {
			plan := RenamePlan{OldPath: "assets/" + tc.old, NewPath: "assets/new.png"}
			source := "> [!mf-private]\n" + tc.line + "\n"
			actual, err := plan.rewrite(t.Context(), source, "docs/article.md")
			require.NoError(t, err)
			require.Equal(t, source, actual)
			require.Len(t, plan.ManualReview, 2)
			require.Positive(t, plan.ManualReview[0].Column)
			require.Greater(t, plan.ManualReview[1].Column, plan.ManualReview[0].Column)
		})
	}
}

func TestRenameReportsMultipleManualPositionsOnOneLine(t *testing.T) {
	plan := RenamePlan{OldPath: "assets/logo.png", NewPath: "assets/new.png"}
	_, err := plan.rewrite(t.Context(), "logo.png and logo.png", "docs/article.md")
	require.NoError(t, err)
	require.Len(t, plan.ManualReview, 2)
	require.Equal(t, Location{"docs/article.md", 1, 1}, plan.ManualReview[0].Location)
	require.Equal(t, Location{"docs/article.md", 1, 14}, plan.ManualReview[1].Location)
}

func TestCanceledAssetPlanningAndScan(t *testing.T) {
	root, project := renameFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := PlanRename(ctx, root, project, "named", "assets/new.png", false)
	require.ErrorIs(t, err, context.Canceled)
	_, err = Check(ctx, project)
	require.ErrorIs(t, err, context.Canceled)
	_, err = scan(ctx, project, filepath.Join(project, "assets"), true)
	require.ErrorIs(t, err, context.Canceled)
	_, err = lifecycle.SnapshotFilesContext(ctx, root, []string{"missing"})
	require.ErrorIs(t, err, context.Canceled)
	require.NoDirExists(t, filepath.Join(root, ".mind-forge"))
}

func TestRenameConflictDiagnosticsPreservePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name       string
		selector   string
		registered bool
		kind       string
		message    string
	}{
		{"registered target", "named", true, "usage", "an asset at 'assets/target.png' already exists"},
		{"unregistered file", "named", false, "file_exists", "refusing to overwrite existing file: assets/target.png"},
		{"unknown selector", "unknown", true, "not_found", "asset 'unknown' not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, project := renameFixture(t)
			if tc.registered {
				input := putAsset(t, t.TempDir(), "target.png", "target bytes")
				_, err := (Service{}).Add(project, project, input, AddOptions{})
				require.NoError(t, err)
			} else {
				putAsset(t, project, "assets/target.png", "target bytes")
			}
			before, err := lifecycle.SnapshotFiles(root, []string{"."})
			require.NoError(t, err)
			assertDiagnostic := func(err error) {
				t.Helper()
				var failure *outcome.Error
				require.ErrorAs(t, err, &failure)
				require.Equal(t, tc.kind, failure.Kind)
				require.Equal(t, tc.message, failure.Message)
			}
			_, err = PlanRename(t.Context(), root, project, tc.selector, "assets/target.png", false)
			assertDiagnostic(err)
			assertDiagnostic((Service{}).Rename(project, tc.selector, "assets/target.png", false))
			after, err := lifecycle.SnapshotFiles(root, []string{"."})
			require.NoError(t, err)
			require.Equal(t, before, after)
			require.NoDirExists(t, filepath.Join(root, ".mind-forge"))
			require.NoDirExists(t, filepath.Join(project, ".mind-forge"))
		})
	}
}
