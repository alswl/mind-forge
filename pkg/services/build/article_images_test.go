package build

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/require"
)

const testImageConfig = `schema: '1'
build:
  banner: {text: Banner sentinel, level: note}
  article_images:
    'article:docs/sample.md':
      metadata:
        copyright: Copyright sentinel
        tags: []
        watermark: Sample
      renders:
        - id: cover
          select: [watermark, banner.text, tags, copyright]
          sources: [sample.svg]
          target: generated/cover.png
          renderer:
            executable: ./tools/sample-render
            args: [fixed, ../scratch]
`

const testPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"

func imageFixture(t *testing.T, config string) string {
	t.Helper()
	root := buildTestRoot(t)
	putBuildFile(t, root, "mind.yaml", config)
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Sample\n  article_path: docs/sample.md\n")
	putBuildFile(t, root, "docs/sample.md", "# Sample\n\n![Cover](../assets/generated/cover.png)\n")
	putBuildFile(t, root, "assets/sample.svg", "source A")
	program := putBuildFile(t, root, "tools/sample-render", "component mock executable")
	require.NoError(t, os.Chmod(program, 0755))
	return root
}

func TestArticleImageRetryAfterRestoringSuccessfulInputs(t *testing.T) {
	for _, optional := range []bool{false, true} {
		name := "required"
		config := testImageConfig
		if optional {
			name = "optional"
			config = strings.Replace(config, "          renderer:", "          failure: optional\n          renderer:", 1)
		}
		t.Run(name, func(t *testing.T) {
			root := imageFixture(t, config)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			failing := false
			var request imageRequest
			png, err := base64.StdEncoding.DecodeString(testPNG)
			require.NoError(t, err)
			run := func(cmd *exec.Cmd) error {
				calls++
				require.Equal(t, []string{"fixed", "../scratch"}, cmd.Args[1:])
				require.Empty(t, cmd.Env)
				require.NotNil(t, cmd.Env)
				require.Nil(t, cmd.Stdout)
				require.Nil(t, cmd.Stderr)
				require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
				require.Equal(t, 1, request.Version)
				require.Len(t, request.Metadata, 4)
				require.Equal(t, []any{}, request.Metadata["tags"])
				require.NotContains(t, request.Metadata, "banner.level")
				require.Equal(t, []string{filepath.Join(root, "assets/sample.svg")}, request.Sources)
				if failing {
					require.NoError(t, os.WriteFile(request.Output, []byte("partial"), 0600))
					cancel()
					return ctx.Err()
				}
				return os.WriteFile(request.Output, png, 0600)
			}
			options := Options{ProcessIO: ProcessIO{Run: run}}
			preview := func(reason string) *Prepared {
				t.Helper()
				p, err := Prepare(root, root, "sample", Options{DryRun: true})
				require.NoError(t, err)
				require.Equal(t, reason, p.Plan.ImageRenders[0].Reason)
				require.Equal(t, "./tools/sample-render", p.Plan.ImageRenders[0].Renderer)
				encoded, err := json.Marshal(p.Plan.ImageRenders[0])
				require.NoError(t, err)
				require.NotContains(t, string(encoded), "sentinel")
				return p
			}
			build := func(options Options) (Artifact, error) {
				t.Helper()
				p, err := Prepare(root, root, "sample", options)
				require.NoError(t, err)
				artifact, _, err := p.ExecuteArtifact(root, nil)
				return artifact, err
			}
			first := preview("missing_output")
			require.NoDirExists(t, filepath.Join(root, store.ImageStateDirectory))
			require.Zero(t, calls)
			artifact, err := build(options)
			require.NoError(t, err)
			require.Equal(t, "rendered", artifact.ImageRenders[0].Outcome)
			preview("matching_success")
			target := filepath.Join(root, "assets/generated/cover.png")
			before, err := os.Stat(target)
			require.NoError(t, err)
			body, err := os.ReadFile(first.Plan.OutputPath)
			require.NoError(t, err)
			require.Contains(t, string(body), "../assets/generated/cover.png")
			putBuildFile(t, root, "mind.yaml", strings.Replace(config, "Banner sentinel", "changed", 1))
			failing = true
			options.Context = ctx
			_, err = build(options)
			require.ErrorIs(t, err, context.Canceled)
			after, err := os.Stat(target)
			require.NoError(t, err)
			require.Equal(t, before.ModTime(), after.ModTime())
			afterBytes, err := os.ReadFile(target)
			require.NoError(t, err)
			require.Equal(t, png, afterBytes)
			afterBody, err := os.ReadFile(first.Plan.OutputPath)
			require.NoError(t, err)
			require.Equal(t, body, afterBody)
			putBuildFile(t, root, "mind.yaml", config)
			preview("failed_attempt")
			failing = false
			options.Context = nil
			artifact, err = build(options)
			require.NoError(t, err)
			require.Equal(t, "rendered", artifact.ImageRenders[0].Outcome)
			preview("matching_success")
			require.Equal(t, 3, calls)
		})
	}
}

func TestArticleImageCollisionsAndUnavailablePlan(t *testing.T) {
	root := imageFixture(t, testImageConfig)
	require.NoError(t, os.Remove(filepath.Join(root, "tools/sample-render")))
	p, err := Prepare(root, root, "sample", Options{DryRun: true})
	require.NoError(t, err)
	require.Equal(t, "renderer_unavailable", p.Plan.ImageRenders[0].Reason)
	alias := filepath.Join(root, "alias.md")
	require.NoError(t, os.Link(filepath.Join(root, "assets/sample.svg"), alias))
	for _, out := range []string{alias, filepath.Join(root, "assets/generated/cover.png")} {
		_, err := Prepare(root, root, "sample", Options{Out: &out})
		require.ErrorContains(t, err, "article output conflicts")
	}
	_, _, err = p.ExecuteArtifact(root, nil)
	var failure *outcome.Error
	require.ErrorAs(t, err, &failure)
	require.Contains(t, failure.Message, "dry-run")
	require.NoDirExists(t, filepath.Join(root, store.ImageStateDirectory))
}

func TestArticleImageMindOutputLayouts(t *testing.T) {
	for _, layout := range []string{"category", "bundle"} {
		for _, blocks := range []bool{false, true} {
			t.Run(layout+map[bool]string{true: "/blocks", false: "/file"}[blocks], func(t *testing.T) {
				root := buildTestRoot(t)
				project := filepath.Join(root, "notes")
				config := strings.Replace(testImageConfig, "'article:docs/sample.md'", "'output:notes::idea::sample'", 1)
				putBuildFile(t, project, "mind.yaml", "content_layout: "+layout+"\nminds: {idea: {}}\n"+config)
				path, assets := "outputs/idea/sample", "assets/idea"
				if layout == "bundle" {
					path, assets = "idea/outputs/sample", "idea/assets"
				}
				if blocks {
					path += "/10-title"
				}
				putBuildFile(t, project, path+".md", "# Sample\n")
				putBuildFile(t, project, assets+"/sample.svg", "source")
				p, err := Prepare(root, project, "notes::idea::sample", Options{DryRun: true})
				require.NoError(t, err)
				require.Len(t, p.Plan.ImageRenders, 1)
				require.Equal(t, assets+"/generated/cover.png", p.Plan.ImageRenders[0].Target)
				require.Equal(t, "renderer_unavailable", p.Plan.ImageRenders[0].Reason)
			})
		}
	}
}

func TestArticleImageConfiguredAndExplicitLegacyDirectory(t *testing.T) {
	config := strings.Replace(testImageConfig, "build:", "build:\n  articles: {sample: {article_dir: docs/sample}}", 1)
	config = strings.Replace(config, "article:docs/sample.md", "article:docs/sample", 1)
	root := imageFixture(t, config)
	putBuildFile(t, root, "mind-index.yaml", "schema: '1'\narticles:\n- title: Sample\n  article_path: docs/sample/\n")
	putBuildFile(t, root, "docs/sample/01-title.md", "# Sample\n")
	path := filepath.Join(root, "docs/sample")
	for _, explicit := range []*string{nil, &path} {
		p, err := Prepare(root, root, "sample", Options{Source: explicit, DryRun: true})
		require.NoError(t, err)
		require.Equal(t, "article:docs/sample", p.Plan.ImageRenders[0].Owner)
	}
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		var request imageRequest
		require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
		data, err := base64.StdEncoding.DecodeString(testPNG)
		require.NoError(t, err)
		return os.WriteFile(request.Output, data, 0600)
	}}}
	for _, action := range []string{"rendered", "reused"} {
		p, err := Prepare(root, root, "sample", options)
		require.NoError(t, err)
		artifact, _, err := p.ExecuteArtifact(root, nil)
		require.NoError(t, err)
		require.Equal(t, action, artifact.ImageRenders[0].Outcome)
	}
	other := putBuildFile(t, root, "elsewhere/sample.md", "# Unmanaged\n")
	_, err := Prepare(root, root, "sample", Options{Source: &other})
	require.ErrorContains(t, err, "owner does not match")
}

func TestArticleImageInvalidStagedOutputAndIncompleteAttempt(t *testing.T) {
	root := imageFixture(t, testImageConfig)
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		var request imageRequest
		require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
		return os.WriteFile(request.Output, []byte("not a PNG"), 0600)
	}}}
	p, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	_, _, err = p.ExecuteArtifact(root, nil)
	var failure *outcome.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, "image_render_failed", failure.Kind)
	require.Len(t, failure.ImageRenders, 1)
	require.Equal(t, "invalid_output", *failure.ImageRenders[0].FailureKind)
	require.NoFileExists(t, p.Plan.OutputPath)
	require.NoFileExists(t, p.imageJobs[0].target)
	records, err := store.ReadImageRecords(root)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.Equal(t, "failed", records[0].Attempt)
	record := records[0]
	record.Attempt = "pending"
	dir := filepath.Join(root, store.ImageStateDirectory, store.ImageStateKey(p.imageLockPath(p.imageJobs[0].target)))
	require.NoError(t, store.WriteImageRecord(dir, record))
	p, err = Prepare(root, root, "sample", Options{DryRun: true})
	require.NoError(t, err)
	require.Equal(t, "incomplete_attempt", p.Plan.ImageRenders[0].Reason)
}

func TestArticleImageConcurrentBuildReplansUnderTargetLock(t *testing.T) {
	root := imageFixture(t, testImageConfig)
	data, err := base64.StdEncoding.DecodeString(testPNG)
	require.NoError(t, err)
	rendering := make(chan struct{}, 2)
	release := make(chan struct{})
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		var request imageRequest
		if err := json.NewDecoder(cmd.Stdin).Decode(&request); err != nil {
			return err
		}
		rendering <- struct{}{}
		<-release
		return os.WriteFile(request.Output, data, 0600)
	}}}
	first, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	second, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	type result struct {
		artifact Artifact
		err      error
	}
	results := make(chan result, 2)
	execute := func(p *Prepared) {
		artifact, _, err := p.ExecuteArtifact(root, nil)
		results <- result{artifact, err}
	}
	go execute(first)
	<-rendering
	go execute(second)
	close(release)

	var outcomes []string
	for range 2 {
		result := <-results
		require.NoError(t, result.err)
		require.Len(t, result.artifact.ImageRenders, 1)
		outcomes = append(outcomes, result.artifact.ImageRenders[0].Outcome)
	}
	require.ElementsMatch(t, []string{"rendered", "reused"}, outcomes)
	require.Empty(t, rendering)
}

func TestArticleImagePreflightIncludesVirtualArticleArtifact(t *testing.T) {
	for _, existingAssets := range []bool{true, false} {
		config := strings.Replace(testImageConfig, "sources: [sample.svg]", "sources: []", 1)
		config += `  pipeline:
    - name: article-to-svg
      input_extension: md
      output_extension: svg
      command: "convert {input} {output}"
    - name: svg-to-png
      input_extension: svg
      output_extension: png
      command: "convert {input} {output}"
`
		root := imageFixture(t, config)
		if !existingAssets {
			require.NoError(t, os.RemoveAll(filepath.Join(root, "assets")))
		}
		out := filepath.Join(root, "assets/generated/cover.md")
		for _, dry := range []bool{true, false} {
			_, err := Prepare(root, root, "sample", Options{Out: &out, DryRun: dry})
			require.ErrorContains(t, err, "target conflicts with legacy pipeline")
			require.NoFileExists(t, out)
			require.NoDirExists(t, filepath.Join(root, "assets/generated"))
			require.NoDirExists(t, filepath.Join(root, store.ImageStateDirectory))
		}
	}
}

func TestArticleImageRejectsAncestorFileClaims(t *testing.T) {
	root := imageFixture(t, testImageConfig)
	for _, out := range []string{"assets/generated", "assets/generated/cover.png/output.md"} {
		path := filepath.Join(root, out)
		for _, dry := range []bool{true, false} {
			_, err := Prepare(root, root, "sample", Options{Out: &path, DryRun: dry})
			require.ErrorContains(t, err, "article output conflicts with target")
		}
	}
	allowed := filepath.Join(root, "assets/generated/article.md")
	_, err := Prepare(root, root, "sample", Options{Out: &allowed})
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Join(root, "assets/generated"))
}

func TestArticleImageRejectsAmbiguousUnindexedAliasOnlyWhenApplicable(t *testing.T) {
	config := strings.Replace(testImageConfig, "article:docs/sample.md", "article:first/series/sample.md", 1)
	config = strings.Replace(config, "build:", "build:\n  articles: {series/sample: {article_dir: scratch}}", 1)
	root := imageFixture(t, config)
	index := "schema: '1'\narticles:\n- title: First\n  article_path: first/series/sample.md\n- title: Second\n  article_path: second/series/sample.md\n"
	putBuildFile(t, root, "mind-index.yaml", index)
	source := putBuildFile(t, root, "scratch/01-title.md", "# Unindexed\n")
	for _, explicit := range []*string{nil, &source} {
		_, err := Prepare(root, root, "series/sample", Options{Source: explicit, DryRun: true})
		require.ErrorContains(t, err, "ambiguous indexed owner for article images")
	}
	config = strings.Replace(config, "article:first/series/sample.md", "article:docs/sample.md", 1)
	putBuildFile(t, root, "mind.yaml", config)
	putBuildFile(t, root, "mind-index.yaml", index+"- title: Sample\n  article_path: docs/sample.md\n")
	for _, explicit := range []*string{nil, &source} {
		p, err := Prepare(root, root, "series/sample", Options{Source: explicit, DryRun: true})
		require.NoError(t, err)
		require.Empty(t, p.Plan.ImageRenders)
	}
}

func TestArticleImageRevalidatesLaterReuseAfterFirstRenderer(t *testing.T) {
	config := testImageConfig + `        - id: second
          select: [copyright]
          sources: [second.svg]
          target: generated/second.png
          renderer: {executable: ./tools/sample-render, args: [second]}
`
	root := imageFixture(t, config)
	source := putBuildFile(t, root, "assets/second.svg", "before")
	png, err := base64.StdEncoding.DecodeString(testPNG)
	require.NoError(t, err)
	var calls []string
	changeSecond := false
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		calls = append(calls, cmd.Args[1])
		if changeSecond && cmd.Args[1] == "fixed" {
			require.NoError(t, os.WriteFile(source, []byte("after"), 0644))
		}
		var request imageRequest
		require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
		return os.WriteFile(request.Output, png, 0600)
	}}}
	first, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	_, _, err = first.ExecuteArtifact(root, nil)
	require.NoError(t, err)
	putBuildFile(t, root, "assets/sample.svg", "changed")
	second, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	require.Equal(t, "reuse", second.Plan.ImageRenders[1].Action)
	changeSecond = true
	artifact, _, err := second.ExecuteArtifact(root, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"fixed", "second", "fixed", "second"}, calls)
	require.Equal(t, "changed_inputs", artifact.ImageRenders[1].Reason)
	require.Equal(t, "rendered", artifact.ImageRenders[1].Outcome)
}

func TestArticleImageRejectsLegacyPipelineDriftDuringRender(t *testing.T) {
	const legacy = `  pipeline:
    - name: svg-to-png
      input_extension: svg
      output_extension: png
      command: "convert {input} {output}"
`
	root := imageFixture(t, testImageConfig+legacy)
	png, err := base64.StdEncoding.DecodeString(testPNG)
	require.NoError(t, err)
	drift := false
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		var request imageRequest
		require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
		if drift {
			source := putBuildFile(t, root, "assets/generated/cover.svg", "late legacy producer")
			future := time.Now().Add(time.Hour)
			require.NoError(t, os.Chtimes(source, future, future))
			putBuildFile(t, root, "mind.yaml", testImageConfig)
		}
		return os.WriteFile(request.Output, png, 0600)
	}}}
	legacyRunner := func(_, input, output string) error {
		data, err := os.ReadFile(input)
		require.NoError(t, err)
		return os.WriteFile(output, data, 0644)
	}
	build, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	_, _, err = build.ExecuteArtifact(root, legacyRunner)
	require.NoError(t, err)
	target := filepath.Join(root, "assets/generated/cover.png")
	before, err := os.Stat(target)
	require.NoError(t, err)
	article, err := os.ReadFile(build.Plan.OutputPath)
	require.NoError(t, err)
	putBuildFile(t, root, "docs/sample.md", "# Changed article\n")
	putBuildFile(t, root, "assets/sample.svg", "changed explicit input")
	drift = true
	build, err = Prepare(root, root, "sample", options)
	require.NoError(t, err)
	_, _, err = build.ExecuteArtifact(root, legacyRunner)
	after, readErr := os.ReadFile(target)
	require.NoError(t, readErr)
	require.Equal(t, png, after, "the stale legacy pipeline must not overwrite the image")
	var failure *outcome.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, 1, failure.ExitCode())
	require.Equal(t, "image_render_failed", failure.Kind)
	require.Equal(t, "inputs_changed", *failure.ImageRenders[0].FailureKind)
	require.Equal(t, "retained", failure.ImageRenders[0].TargetState)
	afterInfo, err := os.Stat(target)
	require.NoError(t, err)
	require.Equal(t, before.ModTime(), afterInfo.ModTime())
	afterArticle, err := os.ReadFile(build.Plan.OutputPath)
	require.NoError(t, err)
	require.Equal(t, article, afterArticle)
	preview, err := Prepare(root, root, "sample", Options{DryRun: true})
	require.NoError(t, err)
	require.Equal(t, "failed_attempt", preview.Plan.ImageRenders[0].Reason)
}

func TestArticleImageRejectsOutputDestinationDriftDuringRender(t *testing.T) {
	root := imageFixture(t, testImageConfig)
	png, err := base64.StdEncoding.DecodeString(testPNG)
	require.NoError(t, err)
	options := Options{ProcessIO: ProcessIO{Run: func(cmd *exec.Cmd) error {
		var request imageRequest
		require.NoError(t, json.NewDecoder(cmd.Stdin).Decode(&request))
		changed := strings.Replace(testImageConfig, "build:\n", "build:\n  output_dir: moved\n", 1)
		putBuildFile(t, root, "mind.yaml", changed)
		return os.WriteFile(request.Output, png, 0600)
	}}}
	build, err := Prepare(root, root, "sample", options)
	require.NoError(t, err)
	_, _, err = build.ExecuteArtifact(root, nil)
	var failure *outcome.Error
	require.ErrorAs(t, err, &failure)
	require.Equal(t, 1, failure.ExitCode())
	require.Equal(t, "inputs_changed", *failure.ImageRenders[0].FailureKind)
	require.NoFileExists(t, build.Plan.OutputPath)
	require.NoDirExists(t, filepath.Join(root, "moved"))
	require.NoFileExists(t, filepath.Join(root, "assets/generated/cover.png"))
}

func TestLegacyPipelineRefusesProducerOutsideApprovedInventory(t *testing.T) {
	root := buildTestRoot(t)
	target := putBuildFile(t, root, "assets/cover.png", "protected")
	source := putBuildFile(t, root, "assets/cover.svg", "late input")
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(source, future, future))
	calls := 0
	runner := func(_, _, _ string) error {
		calls++
		return nil
	}
	rules := []model.BuildPipelineRule{{Name: "svg", InputExtension: "svg", OutputExtension: "png", Command: "convert {input} {output}"}}
	_, _, err := runPipelineContext(t.Context(), root, filepath.Join(root, "assets"), rules, false, runner,
		pipelineInventory{approved: map[pipelineProducer]bool{}})
	require.ErrorContains(t, err, "legacy pipeline producers changed")
	require.Zero(t, calls)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "protected", string(data))
}
