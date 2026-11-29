package publish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/stretchr/testify/require"
)

func TestLocalOutputEvidenceGuardsActualPayloadAndTarget(t *testing.T) {
	root := t.TempDir()
	putPublish(t, root, "mind.yaml", "schema: '1'\ncontent_layout: category\npublish:\n  targets:\n  - {name: desk, type: local, path: build/desk}\n  - {name: other, type: local, path: build/other}\n  - {name: prompt, type: yuque-prompt}\n")
	const selector = "::pilot::note"
	const source = "outputs/pilot/note.md"
	const artifact = "build/pilot/note.md"
	const bodyA = "# Pilot\n\nDiscuss the draft.\n"
	const bodyB = "# Pilot\n\nDiscuss the follow-up.\n"
	const private = "\n> [!mf-private] Handoff\n> Decision: Keep this private.\n"
	path := filepath.Join(root, "build/desk/pilot/note.md")
	otherPath := filepath.Join(root, "build/other/pilot/note.md")
	desk, other, prompt := "desk", "other", "prompt"
	putPublish(t, root, source, bodyA)
	render := func() string {
		t.Helper()
		p, err := build.Prepare(root, root, selector, build.Options{Context: t.Context()})
		require.NoError(t, err)
		content, revision, _, err := p.RenderWithRevision()
		require.NoError(t, err)
		putPublish(t, root, artifact, content)
		return revision
	}
	status := func(target, revision *string) StatusView {
		t.Helper()
		view, err := Status(t.Context(), root, root, selector, target, revision)
		require.NoError(t, err)
		return view
	}
	call := func(opts RunOptions) (string, error) {
		t.Helper()
		run, _, _, err := Run(root, root, selector, opts)
		if err != nil {
			return "", err
		}
		if run.Local != nil {
			return run.Local.Result, nil
		}
		require.Nil(t, run.Local)
		return run.YuquePrompt.Result, nil
	}
	a := render()
	require.Equal(t, "draft", status(nil, nil).State)
	check := RunOptions{Target: &desk, Revision: &a}
	result, err := call(RunOptions{Target: &desk, Revision: &a, DryRun: true})
	require.NoError(t, err)
	require.Equal(t, "preview", result)
	require.NoFileExists(t, path)
	require.Equal(t, "draft", status(nil, nil).State)
	_, err = call(RunOptions{Target: &desk, Force: true})
	require.ErrorContains(t, err, "requires an explicit target and revision")
	wrong := markdown.Digest("different reviewed bytes")
	_, err = Ready(root, root, selector, RunOptions{Target: &desk, Revision: &a, ExpectedPayload: &wrong})
	require.ErrorContains(t, err, "differs from the supplied digest")
	ready, err := Ready(root, root, selector, check)
	require.NoError(t, err)
	require.Equal(t, markdown.Digest(bodyA), ready.PayloadDigest)
	require.Empty(t, ready.PublishedAt)
	require.Equal(t, "ready", status(&desk, nil).State)

	putPublish(t, root, source, bodyA+private)
	require.Equal(t, a, render())
	require.Equal(t, "ready", status(&desk, nil).State)
	putPublish(t, root, artifact, bodyB)
	_, err = call(check)
	require.ErrorContains(t, err, "build artifact does not match")
	require.NoFileExists(t, path)
	require.Equal(t, "draft", status(&desk, nil).State)
	require.Equal(t, a, render())
	result, err = call(check)
	require.NoError(t, err)
	require.Equal(t, "published", result)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, bodyA, string(raw))
	require.True(t, status(&desk, nil).Records[0].DestinationVerified)
	require.NoFileExists(t, otherPath)

	putPublish(t, root, source, bodyB)
	b := render()
	require.NotEqual(t, a, b)
	require.Equal(t, "draft", status(nil, nil).State)
	require.Equal(t, "published", status(&desk, &a).State)
	_, err = call(RunOptions{Target: &other, Revision: &a})
	require.ErrorContains(t, err, "current Output revision")
	_, err = call(RunOptions{Target: &other, Revision: &b, Force: true})
	require.ErrorContains(t, err, "no approval matches")
	require.NoFileExists(t, otherPath)
	result, err = call(RunOptions{Target: &prompt})
	require.NoError(t, err)
	require.Equal(t, "prompt_generated", result)
	require.Empty(t, status(&prompt, nil).Records)

	checkB := RunOptions{Target: &other, Revision: &b}
	_, err = Ready(root, root, selector, checkB)
	require.NoError(t, err)
	result, err = call(checkB)
	require.NoError(t, err)
	require.Equal(t, "published", result)
	raw, err = os.ReadFile(otherPath)
	require.NoError(t, err)
	require.Equal(t, bodyB, string(raw))
	putPublish(t, root, strings.TrimPrefix(otherPath, root+"/"), "changed outside mf")
	view := status(&other, nil)
	require.Equal(t, "published", view.State)
	require.False(t, view.Records[0].DestinationVerified)
	require.NotEmpty(t, view.Records[0].PublishedAt)
}
