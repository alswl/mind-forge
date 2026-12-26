package build

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"github.com/fsnotify/fsnotify"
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

func (source OutputPreviewSource) readInputs(ctx context.Context, capture bool) (*outputInputs, error) {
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
	metadata, path, err := parseBlockMetadata(blocks)
	if err != nil {
		return nil, previewProblem("Invalid YAML front matter", path, nil)
	}
	body, warnings, err := assembleBlocks(blocks, metadata, false, "")
	if err != nil {
		for i, block := range blocks {
			if _, invalid := markdown.FrontMatterVisibility(block.Content, metadata[i]); invalid != nil {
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
	scan := outputScan{root: root, capture: capture}
	if err := inputs.readAssets(ctx, &scan); err != nil {
		return nil, err
	}
	if err := inputs.readReferences(ctx, &scan); err != nil {
		return nil, err
	}
	inputs.digest = inputs.fingerprint(blocks, scan.assets, scan.references)
	return inputs, ctx.Err()
}

type outputScan struct {
	root               *os.Root
	capture            bool
	assets, references map[string][sha256.Size]byte
}

func (scan *outputScan) read(path string, contents map[string][]byte) ([sha256.Size]byte, error) {
	file, err := files.OpenRegular(scan.root, path)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	defer file.Close()
	if scan.capture {
		data, err := io.ReadAll(file)
		if err != nil {
			return [sha256.Size]byte{}, err
		}
		contents[path] = data
		return sha256.Sum256(data), nil
	}
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return [sha256.Size]byte(hash.Sum(nil)), err
}

func (inputs *outputInputs) readAssets(ctx context.Context, scan *outputScan) error {
	scan.assets = make(map[string][sha256.Size]byte)
	err := fs.WalkDir(scan.root.FS(), inputs.assetsDir, func(path string, entry fs.DirEntry, err error) error {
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
		digest, err := scan.read(filepath.FromSlash(path), inputs.assets)
		if err != nil {
			return previewProblem("Cannot read an Output asset", path, err)
		}
		scan.assets[path] = digest
		return nil
	})
	return err
}

func (inputs *outputInputs) isAsset(path string) bool {
	relative, err := filepath.Rel(inputs.assetsDir, path)
	return err == nil && relative != "." && filepath.IsLocal(relative)
}

func (inputs *outputInputs) readReferences(ctx context.Context, scan *outputScan) error {
	scan.references = make(map[string][sha256.Size]byte)
	raw := []byte(markdownBody(inputs.body))
	doc := htmlMarkdown().Parser().Parse(text.NewReader(raw))
	var referenceError error
	track := func(target string) string {
		_, path := inputs.localReference(target)
		if path == "" || referenceError != nil {
			return target
		}
		if inputs.isAsset(path) {
			return target
		}
		if _, exists := scan.references[path]; exists {
			return target
		}
		if err := ctx.Err(); err != nil {
			referenceError = err
			return target
		}
		digest, err := scan.read(path, inputs.references)
		if err != nil {
			referenceError = previewProblem("Cannot read a referenced resource", path, err)
			return target
		}
		scan.references[path] = digest
		return target
	}
	rewriteHTMLReferences(doc, track)
	rewriteTemplateImages(inputs.template, track)
	return referenceError
}

func (inputs *outputInputs) fingerprint(blocks []Block, assets, references map[string][sha256.Size]byte) [sha256.Size]byte {
	digest := sha256.New()
	metadata, _ := json.Marshal(inputs.rules)
	for _, value := range []string{inputs.title, inputs.template, inputs.body, inputs.assetsDir, inputs.outputDir, string(metadata)} {
		fmt.Fprintf(digest, "%q\n", value)
	}
	for _, block := range blocks {
		fmt.Fprintf(digest, "%q %x\n", block.Path, sha256.Sum256([]byte(block.Content)))
	}
	for _, group := range []map[string][sha256.Size]byte{assets, references} {
		fmt.Fprintln(digest)
		for _, path := range slices.Sorted(maps.Keys(group)) {
			fmt.Fprintf(digest, "%q %x\n", path, group[path])
		}
	}
	return [sha256.Size]byte(digest.Sum(nil))
}

const outputAuditInterval = 3 * time.Second

// Events give saves a fast path. A periodic streaming content audit covers
// dropped events and same-size edits with preserved timestamps.
func (source OutputPreviewSource) Watch(ctx context.Context, report func(*OutputPreview, error) error) error {
	audit := time.NewTimer(outputAuditInterval)
	defer audit.Stop()

	var events <-chan fsnotify.Event
	var watchErrors <-chan error
	watcher, err := fsnotify.NewBufferedWatcher(64)
	if err == nil {
		defer watcher.Close()
		source.watchDirectories(ctx, watcher, source.project)
		events, watchErrors = watcher.Events, watcher.Errors
	}
	debounce := time.NewTimer(fileSaveDebounce)
	debounce.Stop()
	defer debounce.Stop()

	var lastDigest [sha256.Size]byte
	var lastReadProblem string
	var generation uint64
	var lastBuildFailed, retryAfterSave bool
	for ctx.Err() == nil {
		inputs, err := source.readInputs(ctx, false)
		retryFailed := lastBuildFailed && retryAfterSave
		retryAfterSave = false
		if err == nil && (lastReadProblem != "" || inputs.digest != lastDigest || retryFailed) {
			inputs, err = source.readInputs(ctx, true)
			if err == nil {
				page, buildErr := inputs.render(ctx, generation+1, source.streams)
				if ctx.Err() != nil {
					return nil
				}
				if buildErr == nil {
					current, readErr := source.readInputs(ctx, false)
					if readErr != nil || current.digest != inputs.digest {
						continue
					}
					generation++
				}
				lastReadProblem, lastDigest = "", inputs.digest
				lastBuildFailed = buildErr != nil
				if err := report(page, buildErr); err != nil {
					return err
				}
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if err != nil && err.Error() != lastReadProblem {
			if err := report(nil, err); err != nil {
				return err
			}
			lastReadProblem = err.Error()
		}

		audit.Reset(outputAuditInterval)
	waitForSave:
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-audit.C:
				break waitForSave
			case <-debounce.C:
				break waitForSave
			case event, ok := <-events:
				if !ok {
					events = nil
					continue
				}
				if event.Has(fsnotify.Create) {
					source.watchDirectories(ctx, watcher, event.Name)
				}
				// Save operations can leave the content digest unchanged. Retry
				// a failed build once for the debounced save, never for an idle audit.
				if event.Has(fsnotify.Create | fsnotify.Write | fsnotify.Rename | fsnotify.Remove) {
					retryAfterSave = true
				}
				debounce.Reset(fileSaveDebounce)
			case watchErr, ok := <-watchErrors:
				if !ok {
					watchErrors = nil
					continue
				}
				retryAfterSave = retryAfterSave || errors.Is(watchErr, fsnotify.ErrEventOverflow)
				break waitForSave
			}
		}
		debounce.Stop()
	}
	return nil
}

func (source OutputPreviewSource) watchDirectories(ctx context.Context, watcher *fsnotify.Watcher, start string) {
	if ctx.Err() != nil {
		return
	}
	// The audit remains available wherever directory watches cannot be set.
	_ = filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil || !entry.IsDir() {
			return nil
		}
		if path == filepath.Join(source.project, "build") || entry.Name() == ".git" {
			return filepath.SkipDir
		}
		_ = watcher.Add(path)
		return nil
	})
}
