package content

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
	"github.com/stretchr/testify/require"
)

func TestArticleReferenceRelocationsRecoverTogether(t *testing.T) {
	for _, action := range []string{"rename", "move"} {
		for _, recovery := range []string{"resume", "rollback"} {
			t.Run(action+"/"+recovery, func(t *testing.T) {
				root := canonicalPath(t.TempDir())
				alpha := mutationProject(t, root, "alpha")
				beta := mutationProject(t, root, "beta")
				putContent(t, alpha, "docs/old.md", "# Article\n")
				putContent(t, alpha, "prompts/old.md", "---\narticle: docs/old.md\n---\n[article](../docs/old.md#article)\n")
				putContent(t, alpha, "thinking/old.md", "# Notes\n")
				putContent(t, alpha, "mind-index.yaml", "schema: '1'\narticles:\n  docs/old: {title: Article, article_path: docs/old.md}\nprompts:\n  old: {path: prompts/old.md, article: docs/old.md}\nthinking:\n  old: {path: thinking/old.md, article: docs/old.md}\n")
				putContent(t, alpha, "incoming.md", "[article](docs/old.md#article)\n")
				putContent(t, beta, "incoming.md", "[article](../alpha/docs/old.md#article)\n[decoy](docs/decoy/old.md)\n")
				putContent(t, beta, "docs/decoy/old.md", "# Decoy\n")

				var mutation ContentMutation
				var err error
				want := "../alpha/docs/new.md#article"
				if action == "rename" {
					mutation, err = PlanArticleRename(root, alpha, "Article", "new", false, true, time.Time{})
				} else {
					mutation, err = PlanArticleMove(root, alpha, beta, "Article", true, true)
					want = "docs/old.md#article"
				}
				require.NoError(t, err)
				require.Contains(t, mutation.Result.Details["reference_changes"], outcome.ReferenceChange{File: "beta/incoming.md", Old: "../alpha/docs/old.md#article", New: want})
				require.Contains(t, string(mutation.Plan.After["beta/incoming.md"].Bytes), "[decoy](docs/decoy/old.md)")
				before, err := lifecycle.SnapshotFiles(root, []string{"."})
				require.NoError(t, err)
				require.Equal(t, before, mutation.Plan.Before)
				require.NoFileExists(t, filepath.Join(root, ".mind-forge", "lifecycle.json"))

				fault := errors.New("interrupted after first authored stage")
				engine := lifecycle.Engine{Checkpoint: func(stage string) error {
					if stage == "apply:1" {
						return fault
					}
					return nil
				}}
				_, err = engine.Apply(root, mutation.Plan)
				require.ErrorIs(t, err, fault)
				partial, err := lifecycle.SnapshotFiles(root, []string{"."})
				require.NoError(t, err)
				require.NotEqual(t, before, partial)
				wantSnapshot := mutation.Plan.After
				if recovery == "rollback" {
					wantSnapshot = before
				}
				_, err = (lifecycle.Engine{}).Recover(root, recovery == "rollback")
				require.NoError(t, err)
				after, err := lifecycle.SnapshotFiles(root, []string{"."})
				require.NoError(t, err)
				require.Equal(t, wantSnapshot, after)
			})
		}
	}
}
