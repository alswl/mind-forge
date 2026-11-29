package publish

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/stretchr/testify/require"
)

func TestRevisionConfirmationWithoutTargetAndScopedBinding(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	const selector = "::pilot::note"
	const source = "outputs/pilot/note.md"
	const artifact = "build/pilot/note.md"
	const body = "---\ntitle: Pilot\n---\n\n# Pilot\n\nStart with an example.\n"
	const private = "\n> [!mf-private] Handoff\n> Decision: This version.\n"
	const base = "schema: '1'\ncontent_layout: category\n"
	const targets = "publish:\n  targets:\n  - {name: desk, type: local, path: build/desk}\n  - {name: other, type: local, path: build/other}\n"
	putPublish(t, root, "mind.yaml", base)
	putPublish(t, root, source, body)
	render := func() (string, string) {
		t.Helper()
		prepared, err := build.Prepare(root, root, selector, build.Options{Context: t.Context()})
		require.NoError(t, err)
		bytes, revision, _, err := prepared.RenderWithRevision()
		require.NoError(t, err)
		return bytes, revision
	}
	status := func(target, revision *string) StatusView {
		t.Helper()
		view, err := Status(t.Context(), root, root, selector, target, revision)
		require.NoError(t, err)
		return view
	}

	rendered, revision := render()
	confirm := RunOptions{Context: t.Context(), Revision: &revision}
	evidence, err := Ready(root, root, selector, confirm)
	require.NoError(t, err)
	require.Equal(t, markdown.Digest(rendered), evidence.ArtifactDigest)
	require.Empty(t, evidence.Target)
	require.Empty(t, evidence.Destination)
	require.Empty(t, evidence.PublishedAt)
	require.NoDirExists(t, filepath.Join(root, "build"))
	current := status(nil, nil)
	require.Equal(t, "ready", current.State)
	require.Equal(t, evidence, *current.Confirmation)
	require.Empty(t, current.Records)

	putPublish(t, root, source, body+private)
	require.Equal(t, "ready", status(nil, nil).State)
	again, err := Ready(root, root, selector, confirm)
	require.NoError(t, err)
	require.Equal(t, evidence, again)

	putPublish(t, root, "mind.yaml", base+targets)
	putPublish(t, root, artifact, rendered)
	desk, other := "desk", "other"
	run := RunOptions{Context: t.Context(), Target: &desk, Revision: &revision}
	dest := filepath.Join(root, "build/desk/pilot/note.md")
	require.Equal(t, "draft", status(&desk, nil).State)
	_, _, _, err = Run(root, root, selector, run)
	require.ErrorContains(t, err, "no approval matches")
	require.NoFileExists(t, dest)

	changed := run
	changed.FromConfirmation, changed.StripFrontMatter = true, true
	_, err = Ready(root, root, selector, changed)
	require.ErrorContains(t, err, "differs from the confirmed Markdown bytes")
	require.Equal(t, "draft", status(&desk, nil).State)

	bind := run
	bind.FromConfirmation = true
	putPublish(t, root, "mind.yaml", base+targets+"build:\n  banner: {text: Added after confirmation}\n")
	changedBuild, unchangedRevision := render()
	require.Equal(t, revision, unchangedRevision)
	drift := status(nil, nil)
	require.Equal(t, "draft", drift.State)
	require.Equal(t, evidence, *drift.Confirmation)
	require.Equal(t, markdown.Digest(changedBuild), drift.CurrentArtifactDigest)
	require.NotNil(t, drift.ConfirmationMatchesArtifact)
	require.False(t, *drift.ConfirmationMatchesArtifact)
	putPublish(t, root, artifact, changedBuild)
	_, err = Ready(root, root, selector, bind)
	require.ErrorContains(t, err, "differs from the confirmed Markdown bytes")
	require.NoFileExists(t, dest)
	putPublish(t, root, "mind.yaml", base+targets)
	putPublish(t, root, artifact, rendered)
	bound, err := Ready(root, root, selector, bind)
	require.NoError(t, err)
	require.Equal(t, evidence.ArtifactDigest, bound.PayloadDigest)
	require.Equal(t, dest, bound.Destination)
	require.NoFileExists(t, dest)
	require.Equal(t, "ready", status(&desk, nil).State)
	require.Equal(t, "draft", status(&other, nil).State)
	result, _, _, err := Run(root, root, selector, run)
	require.NoError(t, err)
	require.Equal(t, "published", result.Local.Result)
	actual, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Equal(t, rendered, string(actual))

	putPublish(t, root, source, body+"\nEdited public sentence.\n"+private)
	require.Equal(t, "draft", status(nil, nil).State)
	require.Nil(t, status(nil, nil).Confirmation)
	require.Equal(t, evidence, *status(nil, &revision).Confirmation)
	_, err = Ready(root, root, selector, confirm)
	require.ErrorContains(t, err, "current Output revision")
}
