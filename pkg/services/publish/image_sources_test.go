package publish

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/stretchr/testify/require"
)

func TestLegacyImageSourcesPreviewAndDelivery(t *testing.T) {
	root := t.TempDir()
	putPublish(t, root, "mind.yaml", "schema: '1'\npublish:\n  targets:\n  - {name: desk, type: local, path: build/desk}\n  - {name: prompt, type: yuque-prompt}\n")
	putPublish(t, root, "mind-index.yaml", `schema: '1'
articles:
  note: {title: Note, path: docs/note.md}
assets:
  one: {name: one, type: image, path: assets/one.png, source_url: 'https://used.example.invalid/path?q=1&size=2', description: 'Used <b>[credit]</b>'}
  two: {name: two, type: image, path: assets/two.png, description: Second}
  unused: {name: unused, type: image, path: assets/unused.png, source_url: 'https://unused.example.invalid/private'}
  linked: {name: linked, type: image, path: assets/linked.png, description: Linked}
`)
	for _, name := range []string{"one.png", "two.png", "unused.png"} {
		putPublish(t, root, "assets/"+name, "synthetic image")
	}
	require.NoError(t, os.Symlink(filepath.Join(root, "assets/one.png"), filepath.Join(root, "assets/linked.png")))
	body := "# Note\r\n\r\n![second](../assets/two.png)\r\n![first][one]\r\n![repeat](../assets/one.png?q=3)\r\n" +
		"[one]: ../assets/one.png\r\n[unused]: ../assets/unused.png\r\n[link](../assets/unused.png)\r\n![linked](../assets/linked.png)\r\n"
	putPublish(t, root, "outputs/note.md", body)
	desk, prompt := "desk", "prompt"
	destination := filepath.Join(root, "build/desk/note.md")
	_, _, _, err := Run(root, root, "note", RunOptions{Target: &desk})
	require.NoError(t, err)
	raw, err := os.ReadFile(destination)
	require.NoError(t, err)
	require.Equal(t, body, string(raw))
	require.NoError(t, os.Remove(destination))
	opts := RunOptions{Context: t.Context(), Target: &desk, IncludeImageSources: true, DryRun: true}
	preview, _, _, err := Run(root, root, "note", opts)
	require.NoError(t, err)
	expected := body + "\r\n## Image sources\r\n\r\n- two\\.png — Second\r\n" +
		"- [one\\.png](<https://used.example.invalid/path?q=1&amp;size=2>) — Used \\<b\\>\\[credit\\]\\<\\/b\\>\r\n"
	require.Equal(t, expected, *preview.Local.PreviewPayload)
	require.Equal(t, markdown.Digest(expected), preview.Local.PayloadDigest)
	require.NoFileExists(t, destination)
	require.NoDirExists(t, filepath.Dir(destination)+"/.mind-forge")
	opts.DryRun = false
	_, _, _, err = Run(root, root, "note", opts)
	assertPublishExit(t, err, 2)
	wrong := markdown.Digest(body)
	opts.ExpectedPayload = &wrong
	_, _, _, err = Run(root, root, "note", opts)
	assertPublishExit(t, err, 1)
	require.NoFileExists(t, destination)
	opts.ExpectedPayload = &preview.Local.PayloadDigest
	published, _, _, err := Run(root, root, "note", opts)
	require.NoError(t, err)
	require.Nil(t, published.Local.Receipt)
	require.Nil(t, published.Local.PreviewPayload)
	raw, err = os.ReadFile(destination)
	require.NoError(t, err)
	require.Equal(t, expected, string(raw))
	opts.Target = &prompt
	_, _, _, err = Run(root, root, "note", opts)
	assertPublishExit(t, err, 2)

	putPublish(t, root, "mind.yaml", "schema: '1'\npublish:\n  targets:\n  - {name: desk, type: local, path: outputs}\n")
	opts.Target, opts.Force = &desk, true
	_, _, _, err = Run(root, root, "note", opts)
	assertPublishExit(t, err, 2)
	require.ErrorContains(t, err, "overlaps the build artifact")
	raw, err = os.ReadFile(filepath.Join(root, "outputs/note.md"))
	require.NoError(t, err)
	require.Equal(t, body, string(raw))
}

func TestGuardedImageSourcesApproveOnlyThePreviewedPayload(t *testing.T) {
	root := t.TempDir()
	putPublish(t, root, "mind.yaml", "schema: '1'\ncontent_layout: category\npublish:\n  targets:\n  - {name: desk, type: local, path: build/desk}\n")
	const selector = "::pilot::note"
	putPublish(t, root, "outputs/pilot/note.md", "# Pilot\n\n![used](../../assets/pilot/used.png)\n")
	putPublish(t, root, "assets/pilot/used.png", "synthetic image")
	index := "schema: '1'\nassets:\n  used: {name: used, type: image, path: assets/pilot/used.png, description: "
	putPublish(t, root, "mind-index.yaml", index+"Original}\n")
	p, err := build.Prepare(root, root, selector, build.Options{Context: t.Context()})
	require.NoError(t, err)
	body, revision, _, err := p.RenderWithRevision()
	require.NoError(t, err)
	putPublish(t, root, "build/pilot/note.md", body)
	desk := "desk"
	opts := RunOptions{Context: t.Context(), Target: &desk, Revision: &revision, DryRun: true}
	plain, _, _, err := Run(root, root, selector, opts)
	require.NoError(t, err)
	require.Equal(t, markdown.Digest(body), plain.Local.PayloadDigest)
	require.Nil(t, plain.Local.PreviewPayload)
	confirmation, err := Ready(root, root, selector, RunOptions{Revision: &revision})
	require.NoError(t, err)
	require.Equal(t, plain.Local.PayloadDigest, confirmation.ArtifactDigest)
	opts.IncludeImageSources = true
	preview, _, _, err := Run(root, root, selector, opts)
	require.NoError(t, err)
	require.Equal(t, revision, preview.Local.Revision)
	require.NotEqual(t, plain.Local.PayloadDigest, preview.Local.PayloadDigest)
	require.Contains(t, *preview.Local.PreviewPayload, "Original")
	require.NoFileExists(t, preview.Local.Destination)
	opts.DryRun = false
	opts.ExpectedPayload = &preview.Local.PayloadDigest
	opts.FromConfirmation = true
	_, err = Ready(root, root, selector, opts)
	require.ErrorContains(t, err, "differs from the confirmed Markdown")
	opts.FromConfirmation = false
	approval, err := Ready(root, root, selector, opts)
	require.NoError(t, err)
	require.True(t, approval.IncludeImageSources)
	view, err := Status(t.Context(), root, root, selector, &desk, nil)
	require.NoError(t, err)
	require.Equal(t, "ready", view.State)
	putPublish(t, root, "mind-index.yaml", index+"Changed}\n")
	_, _, _, err = Run(root, root, selector, opts)
	require.ErrorContains(t, err, "differs from the supplied digest")
	opts.ExpectedPayload = nil
	_, _, _, err = Run(root, root, selector, opts)
	require.ErrorContains(t, err, "no approval matches")
	require.NoFileExists(t, preview.Local.Destination)
	view, err = Status(t.Context(), root, root, selector, &desk, nil)
	require.NoError(t, err)
	require.Equal(t, "draft", view.State)
	require.Equal(t, revision, view.CurrentRevision)
	putPublish(t, root, "mind-index.yaml", index+"Original}\n")
	delivered, _, _, err := Run(root, root, selector, opts)
	require.NoError(t, err)
	require.Equal(t, approval.PayloadDigest, delivered.Local.Receipt.PayloadDigest)
	raw, err := os.ReadFile(preview.Local.Destination)
	require.NoError(t, err)
	require.Equal(t, *preview.Local.PreviewPayload, string(raw))
	putPublish(t, root, "mind-index.yaml", index+"Different}\n")
	view, err = Status(t.Context(), root, root, selector, &desk, nil)
	require.NoError(t, err)
	require.Len(t, view.Records, 1)
	require.True(t, view.Records[0].DestinationVerified)
	require.Equal(t, approval.PayloadDigest, view.Records[0].PayloadDigest)
}

func TestImageSourcesRefuseUnsupportedModesBeforeWriting(t *testing.T) {
	desk, hash := "desk", markdown.Digest("synthetic")
	for _, config := range []string{"content_layout: bundle\n", "build: {format: html}\n"} {
		root := t.TempDir()
		putPublish(t, root, "mind.yaml", "schema: '1'\n"+config+"publish:\n  targets:\n  - {name: desk, type: local, path: build/desk}\n")
		_, _, _, err := Run(root, root, "note", RunOptions{Target: &desk, ExpectedPayload: &hash, IncludeImageSources: true})
		assertPublishExit(t, err, 2)
		require.NoFileExists(t, filepath.Join(root, "mind-index.yaml"))
		require.NoDirExists(t, filepath.Join(root, "build"))
	}
}

func assertPublishExit(t *testing.T, err error, code int) {
	t.Helper()
	var failure *output.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, code, failure.ExitCode())
}
