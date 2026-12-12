package build

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const previewOutputPath = "projects/lab/outputs/brief/summary"
const previewConfig = `schema: '1'
content_layout: category
build:
  strip_first_h1: true
  banner: {text: Published banner}
  pipeline:
    - name: diagram
      input_extension: d2
      output_extension: svg
      command: d2 {input} {output}
`

func previewFixture(t *testing.T, streams ProcessIO) (OutputPreviewSource, string) {
	t.Helper()
	root := filepath.Join(buildTestRoot(t), "working copy")
	putBuildFile(t, root, "projects/lab/mind.yaml", previewConfig)
	putBuildFile(t, root, previewOutputPath+"/01-title.md", "# Synthetic title\n\nOpening.\n")
	putBuildFile(t, root, previewOutputPath+"/02-body.md", "## Public block\n\n![Diagram](../../../assets/brief/figure%20one.svg)\n\n![Photo](../../../assets/brief/photo.png)\n\n> [!mf-private]\n> Hidden callout ![Hidden](../../../assets/brief/secret.png)\n")
	putBuildFile(t, root, previewOutputPath+"/03-private.md", "---\nmind-forge-visibility: private\n---\nHidden block\n")
	putBuildFile(t, root, "projects/lab/assets/brief/figure one.d2", "asset version one")
	putBuildFile(t, root, "projects/lab/assets/brief/photo.png", "photo one")
	putBuildFile(t, root, "projects/lab/assets/brief/secret.png", "private bytes")
	source, err := NewOutputPreviewSource(root, root, "projects/lab::brief::summary", nil, streams)
	require.NoError(t, err)
	return source, root
}

func previewImage(t *testing.T, page *OutputPreview, suffix string) string {
	t.Helper()
	pattern := regexp.MustCompile(`"resources/[0-9]+/([^"]+/` + regexp.QuoteMeta(suffix) + `)"`)
	match := pattern.FindStringSubmatch(page.HTML)
	require.Len(t, match, 2)
	data, ok := page.Resource(strings.ReplaceAll(match[1], "%20", " "))
	require.True(t, ok)
	return data
}

func TestOutputPreviewReusesPublicationAndStagesPipelineAssets(t *testing.T) {
	var staged string
	source, root := previewFixture(t, ProcessIO{Run: func(cmd *exec.Cmd) error {
		staged = cmd.Dir
		require.NotEmpty(t, staged)
		require.Contains(t, cmd.Args[2], "d2 '")
		require.NotContains(t, cmd.Args[2], "working copy")
		require.Contains(t, cmd.Args[2], "figure one.d2'")
		body, err := os.ReadFile(filepath.Join(staged, "assets/brief/figure one.d2"))
		require.NoError(t, err)
		return os.WriteFile(filepath.Join(staged, "assets/brief/figure one.svg"), body, 0600)
	}})
	priorSVG := putBuildFile(t, root, "projects/lab/assets/brief/figure one.svg", "stale published svg")
	indexPath := putBuildFile(t, root, "projects/lab/mind-index.yaml", "schema: '1'\\n")
	p, err := Prepare(root, filepath.Join(root, "projects/lab"), source.identity, Options{Format: "html"})
	require.NoError(t, err)
	formal, _, err := p.Render()
	require.NoError(t, err)
	page, err := source.Preview(t.Context(), 1)
	require.NoError(t, err)
	for _, body := range []string{page.HTML, formal} {
		require.Contains(t, body, "Opening.")
		require.Contains(t, body, "Public block")
		require.Contains(t, body, "Published banner")
		require.NotContains(t, body, "<h1>")
		require.NotContains(t, body, "Hidden callout")
		require.NotContains(t, body, "Hidden block")
		require.NotContains(t, body, "secret.png")
	}
	require.Len(t, page.resources, 2)
	require.Equal(t, "asset version one", previewImage(t, page, "figure%20one.svg"))
	require.Equal(t, "photo one", previewImage(t, page, "photo.png"))
	putBuildFile(t, root, "projects/lab/assets/brief/photo.png", "photo two")
	require.Equal(t, "photo one", previewImage(t, page, "photo.png"))
	require.NoFileExists(t, filepath.Join(root, "projects/lab/build/brief/summary.html"))
	require.NoDirExists(t, staged)
	svg, err := os.ReadFile(priorSVG)
	require.NoError(t, err)
	require.Equal(t, "stale published svg", string(svg))
	index, err := os.ReadFile(indexPath)
	require.NoError(t, err)
	require.Equal(t, "schema: '1'\\n", string(index))
}

func TestOutputPreviewPipelineDiagnosticsDoNotExposeRawInput(t *testing.T) {
	source, _ := previewFixture(t, ProcessIO{Run: func(cmd *exec.Cmd) error {
		fmt.Fprintln(cmd.Stderr, "figure one.d2:42:7: private authored text")
		fmt.Fprint(cmd.Stderr, strings.Repeat("private data", 5000))
		return errors.New("private text and shell arguments")
	}})
	page, err := source.Preview(t.Context(), 1)
	require.Nil(t, page)
	require.ErrorContains(t, err, `Pipeline rule "diagram" failed for "assets/brief/figure one.d2:42:7"`)
	require.Less(t, len(err.Error()), 300)
	require.NotContains(t, err.Error(), "private")
	require.NotContains(t, err.Error(), "/var/")
	source.streams.Run = func(_ *exec.Cmd) error { return nil }
	_, err = source.Preview(t.Context(), 1)
	require.ErrorContains(t, err, "did not produce a regular output")
}

func TestOutputWatchKeepsFinalAtomicSaveDuringBuildAndRecovers(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var calls int
	source, root := previewFixture(t, ProcessIO{Run: func(cmd *exec.Cmd) error {
		calls++
		if calls == 1 {
			close(started)
			select {
			case <-release:
			case <-t.Context().Done():
				return t.Context().Err()
			}
		}
		body, err := os.ReadFile(filepath.Join(cmd.Dir, "assets/brief/figure one.d2"))
		if err != nil {
			return err
		}
		if string(body) == "broken" {
			return errors.New("simulated renderer failure")
		}
		return os.WriteFile(filepath.Join(cmd.Dir, "assets/brief/figure one.svg"), body, 0600)
	}})
	type result struct {
		page *OutputPreview
		err  error
	}
	results := make(chan result, 8)
	done := make(chan error, 1)
	go func() {
		done <- source.Watch(t.Context(), func(page *OutputPreview, err error) error {
			results <- result{page, err}
			return nil
		})
	}()
	next := func() result {
		t.Helper()
		select {
		case got := <-results:
			return got
		case err := <-done:
			t.Fatalf("watch stopped: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for rebuild")
		}
		return result{}
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("initial build did not start")
	}
	save := func(path, value string) {
		t.Helper()
		tmp := putBuildFile(t, root, path+".swap", value)
		require.NoError(t, os.Rename(tmp, filepath.Join(root, path)))
	}
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	for i := range 4 {
		save(previewOutputPath+"/01-title.md", fmt.Sprintf("# Title\n\nLatest %d\n", i))
	}
	save("projects/lab/assets/brief/figure one.d2", "asset version two")
	close(release)
	first := next()
	require.NoError(t, first.err)
	require.Contains(t, first.page.HTML, "Latest 3")
	require.Equal(t, "asset version two", previewImage(t, first.page, "figure%20one.svg"))

	save("projects/lab/assets/brief/figure one.d2", "broken")
	failure := next()
	require.Nil(t, failure.page)
	require.ErrorContains(t, failure.err, "Pipeline rule")
	require.Equal(t, "asset version two", previewImage(t, first.page, "figure%20one.svg"))

	save("projects/lab/assets/brief/figure one.d2", "repaired")
	save("projects/lab/assets/brief/photo.png", "photo after rename")
	repaired := next()
	require.NoError(t, repaired.err)
	require.Equal(t, "repaired", previewImage(t, repaired.page, "figure%20one.svg"))
	require.Equal(t, "photo after rename", previewImage(t, repaired.page, "photo.png"))
}

func TestOutputAuditStreamsAssetsAndDetectsSameTimestampEdits(t *testing.T) {
	source, root := previewFixture(t, ProcessIO{})
	audit, err := source.readInputs(t.Context(), false)
	require.NoError(t, err)
	require.Empty(t, audit.assets)
	require.Empty(t, audit.references)
	snapshot, err := source.readInputs(t.Context(), true)
	require.NoError(t, err)
	require.NotEmpty(t, snapshot.assets)
	require.Equal(t, snapshot.digest, audit.digest)

	path := filepath.Join(root, "projects/lab/assets/brief/photo.png")
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte("photo two"), 0644))
	require.NoError(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
	updated, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, info.Size(), updated.Size())
	require.Equal(t, info.ModTime(), updated.ModTime())

	changed, err := source.readInputs(t.Context(), false)
	require.NoError(t, err)
	require.Empty(t, changed.assets)
	require.NotEqual(t, audit.digest, changed.digest)
}
