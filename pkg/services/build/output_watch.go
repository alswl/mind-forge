package build

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	files "github.com/alswl/mind-forge/pkg/dal/preview"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/yuin/goldmark/text"
)

type OutputPreviewSource struct {
	repo, project, identity string
	streams                 ProcessIO
}

func NewOutputPreviewSource(repo, cwd, selector string, projectSelector *string, streams ProcessIO) (OutputPreviewSource, error) {
	project, err := content.ProjectFor(repo, cwd, projectSelector, &selector)
	if err != nil {
		return OutputPreviewSource{}, err
	}
	location, err := content.ResolveOutput(repo, project, selector)
	if err != nil {
		var diagnostic *outcome.Error
		if errors.As(err, &diagnostic) && diagnostic.Kind == "parse_error" {
			err = previewProblem("Cannot parse the Output project configuration", "mind.yaml", nil)
		}
		return OutputPreviewSource{}, err
	}
	repo, err = filepath.EvalSymlinks(repo)
	if err != nil {
		return OutputPreviewSource{}, previewProblem("Cannot resolve the Mind Repo", "", err)
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return OutputPreviewSource{}, previewProblem("Cannot resolve the Output project", "", err)
	}
	return OutputPreviewSource{repo: repo, project: project, identity: location.Identity, streams: streams}, nil
}

type outputInputs struct {
	body, title, template, assetsDir, outputDir string
	rules                                       []model.BuildPipelineRule
	assets, references                          map[string][]byte
	digest                                      [sha256.Size]byte
}

func (source OutputPreviewSource) readInputs(ctx context.Context) (*outputInputs, error) {
	p, err := Prepare(source.repo, source.project, source.identity, Options{Format: "html", Context: ctx})
	if err != nil {
		return nil, previewProblem("Cannot prepare the Output; check the project configuration and source", "", err)
	}
	if p.Location == nil || p.Location.Identity != source.identity {
		return nil, previewProblem("The selected managed Output no longer resolves", "", nil)
	}
	blocks, err := p.readBlocks()
	if err != nil {
		return nil, previewProblem("Cannot read the Output blocks", "", err)
	}
	body, warnings, err := AssembleBlocks(blocks, false, "")
	if err != nil {
		for _, block := range blocks {
			if _, invalid := markdown.BlockVisibility(block.Content); invalid != nil {
				return nil, previewProblem("Expected mind-forge-visibility to be public or private", block.Path, nil)
			}
		}
		return nil, previewProblem("The title block cannot be private", blocks[0].Path, nil)
	}
	assetsDir, err := filepath.Rel(p.project, p.assets)
	if err != nil || !filepath.IsLocal(assetsDir) {
		return nil, previewProblem("Asset directory is outside the project", "", nil)
	}
	outputDir, err := filepath.Rel(p.project, filepath.Dir(p.Plan.OutputPath))
	if err != nil || !filepath.IsLocal(outputDir) {
		return nil, previewProblem("Build directory is outside the project", "", nil)
	}
	inputs := &outputInputs{
		body: p.decorateBody(body, &warnings), title: p.Plan.Article, template: p.template,
		assetsDir: assetsDir, outputDir: outputDir, rules: p.config.Pipeline,
		assets: make(map[string][]byte), references: make(map[string][]byte),
	}
	root, err := os.OpenRoot(p.project)
	if err != nil {
		return nil, previewProblem("Cannot open the Output project", "", err)
	}
	defer root.Close()
	if err := inputs.readAssets(ctx, root); err != nil {
		return nil, err
	}
	if err := inputs.readReferences(ctx, root); err != nil {
		return nil, err
	}
	inputs.digest = inputs.fingerprint(blocks)
	return inputs, ctx.Err()
}

func (inputs *outputInputs) readAssets(ctx context.Context, root *os.Root) error {
	err := fs.WalkDir(root.FS(), inputs.assetsDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == inputs.assetsDir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return previewProblem("Cannot enumerate Output assets", path, err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := files.ReadRegular(root, filepath.FromSlash(path))
		if err != nil {
			return previewProblem("Cannot read an Output asset", path, err)
		}
		inputs.assets[path] = data
		return nil
	})
	return err
}

func (inputs *outputInputs) isAsset(path string) bool {
	relative, err := filepath.Rel(inputs.assetsDir, path)
	return err == nil && relative != "." && filepath.IsLocal(relative)
}

func (inputs *outputInputs) readReferences(ctx context.Context, root *os.Root) error {
	raw := []byte(markdownBody(inputs.body))
	doc := htmlMarkdown().Parser().Parse(text.NewReader(raw))
	var referenceError error
	rewriteHTMLReferences(doc, func(target string) string {
		_, path := inputs.localReference(target)
		if path == "" || referenceError != nil {
			return target
		}
		if inputs.isAsset(path) {
			return target
		}
		if _, exists := inputs.references[path]; exists {
			return target
		}
		if err := ctx.Err(); err != nil {
			referenceError = err
			return target
		}
		data, err := files.ReadRegular(root, path)
		if err != nil {
			referenceError = previewProblem("Cannot read a referenced resource", path, err)
			return target
		}
		inputs.references[path] = data
		return target
	})
	return referenceError
}

func (inputs *outputInputs) fingerprint(blocks []Block) [sha256.Size]byte {
	digest := sha256.New()
	metadata, _ := json.Marshal(inputs.rules)
	for _, value := range []string{inputs.title, inputs.template, inputs.body, inputs.assetsDir, inputs.outputDir, string(metadata)} {
		fmt.Fprintf(digest, "%q\n", value)
	}
	for _, block := range blocks {
		fmt.Fprintf(digest, "%q %x\n", block.Path, sha256.Sum256([]byte(block.Content)))
	}
	for _, group := range []map[string][]byte{inputs.assets, inputs.references} {
		fmt.Fprintln(digest)
		for _, path := range slices.Sorted(maps.Keys(group)) {
			fmt.Fprintf(digest, "%q %x\n", path, sha256.Sum256(group[path]))
		}
	}
	return [sha256.Size]byte(digest.Sum(nil))
}

const outputScanInterval = 300 * time.Millisecond

// Scan by content so atomic replacements, newly discovered dependencies, and
// edits during a running pipeline all participate without watching build output.
func (source OutputPreviewSource) Watch(ctx context.Context, report func(*OutputPreview, error) error) error {
	ticker := time.NewTicker(outputScanInterval)
	defer ticker.Stop()

	var lastDigest [sha256.Size]byte
	var lastReadProblem string
	var generation uint64
	for ctx.Err() == nil {
		inputs, err := source.readInputs(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			if err.Error() != lastReadProblem {
				if err := report(nil, err); err != nil {
					return err
				}
				lastReadProblem = err.Error()
			}
		case lastReadProblem != "" || inputs.digest != lastDigest:
			lastReadProblem = ""
			page, err := inputs.render(ctx, generation+1, source.streams)
			if ctx.Err() != nil {
				return nil
			}
			// If any input changed during rendering, rebuild the new snapshot
			// before publishing. A reverted edit can safely keep the old page.
			if err == nil {
				current, readErr := source.readInputs(ctx)
				if readErr != nil || current.digest != inputs.digest {
					continue
				}
				generation++
			}
			lastDigest = inputs.digest
			if err := report(page, err); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}
