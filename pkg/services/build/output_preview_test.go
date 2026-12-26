package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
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
	const hidden = "---\n\"mind-forge-visibility\": private # internal\n---\n## Hidden heading\n\nHidden paragraph.\n"
	putBuildFile(t, root, previewOutputPath+"/04-notes.md", hidden)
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
		require.NotContains(t, body, "Hidden heading")
		require.NotContains(t, body, "Hidden paragraph.")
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

	putBuildFile(t, root, previewOutputPath+"/01-title.md", hidden)
	page, err = source.Preview(t.Context(), 2)
	require.ErrorContains(t, err, "The title block cannot be private")
	require.Nil(t, page)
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

func TestOutputWatchRetriesIdenticalSaveAfterRendererFailure(t *testing.T) {
	for _, startup := range []bool{false, true} {
		t.Run(fmt.Sprintf("startup=%t", startup), func(t *testing.T) {
			t.Parallel()
			var fail atomic.Bool
			fail.Store(startup)
			source, root := previewFixture(t, ProcessIO{Run: func(cmd *exec.Cmd) error {
				if fail.Load() {
					return errors.New("temporary renderer failure")
				}
				return os.WriteFile(filepath.Join(cmd.Dir, "assets/brief/figure one.svg"), []byte("diagram"), 0600)
			}})
			type result struct {
				page *OutputPreview
				err  error
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			results := make(chan result, 4)
			go func() {
				_ = source.Watch(ctx, func(page *OutputPreview, err error) error {
					select {
					case results <- result{page, err}:
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				})
			}()
			next := func() result {
				t.Helper()
				select {
				case result := <-results:
					return result
				case <-time.After(4 * time.Second):
					t.Fatal("identical save did not retry the failed Output")
					return result{}
				}
			}
			file := filepath.Join(root, previewOutputPath, "01-title.md")
			if !startup {
				require.NoError(t, next().err)
				fail.Store(true)
				require.NoError(t, os.WriteFile(file, []byte("# Changed\n\nAfter edit.\n"), 0644))
			}
			require.ErrorContains(t, next().err, "Pipeline rule")
			fail.Store(false)

			// A periodic audit alone must not keep rerunning the failed command.
			select {
			case got := <-results:
				t.Fatalf("retried without a new save: %v", got.err)
			case <-time.After(outputAuditInterval + 250*time.Millisecond):
			}
			body, err := os.ReadFile(file)
			require.NoError(t, err)
			if startup {
				temporary := file + ".saving"
				require.NoError(t, os.WriteFile(temporary, body, 0644))
				require.NoError(t, os.Rename(temporary, file))
			} else {
				require.NoError(t, os.WriteFile(file, body, 0644))
			}
			got := next()
			require.NoError(t, got.err)
			require.NotNil(t, got.page)
		})
	}
}

func TestOutputPreviewSnapshotsAllowedTemplateImages(t *testing.T) {
	source, root := previewFixture(t, ProcessIO{Run: func(cmd *exec.Cmd) error {
		return os.WriteFile(filepath.Join(cmd.Dir, "assets/brief/figure one.svg"), []byte("diagram"), 0600)
	}})
	putBuildFile(t, root, "projects/lab/mind.yaml", strings.Replace(previewConfig, "build:\n", "build:\n  html_template: templates/preview.html\n", 1))
	putBuildFile(t, root, "projects/lab/templates/preview.html", `<aside><img src="../../assets/brief/logo.png"><img src="../../extras/badge.png"><img src="../../../escape.png"><img src="https://example.com/public.png?one=1&amp;two=2"><script>alert(1)</script></aside><main>{{content}}</main>`)
	putBuildFile(t, root, "projects/lab/assets/brief/logo.png", "logo one")
	putBuildFile(t, root, "projects/lab/extras/badge.png", "badge one")
	putBuildFile(t, root, "projects/escape.png", "outside project")
	p, err := Prepare(root, filepath.Join(root, "projects/lab"), source.identity, Options{Format: "html"})
	require.NoError(t, err)
	formal, _, err := p.Render()
	require.NoError(t, err)
	require.Contains(t, formal, `src="../../assets/brief/logo.png"`)
	require.Contains(t, formal, `src="../../extras/badge.png"`)

	before, err := source.readInputs(t.Context(), false)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pages := make(chan *OutputPreview, 2)
	done := make(chan error, 1)
	go func() {
		done <- source.Watch(ctx, func(page *OutputPreview, err error) error {
			if err != nil {
				return err
			}
			select {
			case pages <- page:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	next := func() *OutputPreview {
		t.Helper()
		select {
		case page := <-pages:
			return page
		case err := <-done:
			t.Fatalf("watch stopped: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("template image save did not rebuild the Output")
		}
		return nil
	}
	page := next()
	require.Equal(t, "logo one", previewImage(t, page, "logo.png"))
	require.Equal(t, "badge one", previewImage(t, page, "badge.png"))
	require.Contains(t, page.HTML, `src="https://example.com/public.png?one=1&amp;two=2"`)
	require.NotContains(t, page.HTML, "escape.png")
	require.NotContains(t, page.HTML, "alert(1)")
	require.NotContains(t, page.HTML, "Hidden callout")

	putBuildFile(t, root, "projects/lab/extras/badge.png", "badge two")
	after, err := source.readInputs(t.Context(), false)
	require.NoError(t, err)
	require.NotEqual(t, before.digest, after.digest)
	replacement := next()
	require.Contains(t, replacement.HTML, `src="resources/2/`)
	require.Equal(t, "badge two", previewImage(t, replacement, "badge.png"))
	require.Equal(t, "badge one", previewImage(t, page, "badge.png"))
}

func TestOutputWatchDirectoriesDoesNotRegisterAfterCancel(t *testing.T) {
	source, _ := previewFixture(t, ProcessIO{})
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	defer watcher.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	source.watchDirectories(ctx, watcher, source.project)
	require.Empty(t, watcher.WatchList())
}
