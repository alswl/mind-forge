package deck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	dal "github.com/alswl/mind-forge/pkg/dal/report"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/report"
)

const barChart = "builtin/bar-chart-v1"

// RenderPages prepares and renders only the selected pages. The worker receives
// static fragments and bound values without access to author paths.
func RenderPages(ctx context.Context, repo, project string, selection Selection, worker report.Worker) ([]report.DeckFragment, error) {
	pages, err := PrepareRender(ctx, repo, project, selection)
	if err != nil {
		return nil, err
	}
	return report.RenderDeck(ctx, worker, pages)
}

// PrepareRender resolves named bindings and converts Markdown for the worker.
func PrepareRender(ctx context.Context, repo, project string, selection Selection) ([]report.DeckPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config, err := content.ConfigFor(project)
	if err != nil {
		return nil, err
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return prepareRender(ctx, repo, project, selection, root, config, layout)
}

func prepareRender(ctx context.Context, repo, project string, selection Selection, root *os.Root, config *model.MindConfig, layout model.EffectiveLayout) ([]report.DeckPage, error) {
	bindings := deckBindings{root: root, repo: repo, project: project, assets: layout.Assets}
	if config.Deck != nil {
		bindings.registry = config.Deck.Renderers
	}
	if len(selection.Pages) == 0 {
		return nil, fmt.Errorf("%w: no selected deck pages", report.ErrInvalid)
	}
	pages := make([]report.DeckPage, 0, len(selection.Pages))
	for _, page := range selection.Pages {
		result := report.DeckPage{ID: page.ID, Title: page.Title, Blocks: make([]report.DeckBlock, 0, len(page.Blocks))}
		for _, block := range page.Blocks {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			location := fmt.Sprintf("%s: page %s, block %d (%s)", block.Source, page.ID, block.Ordinal, block.Kind)
			prepared, err := bindings.prepare(ctx, block, location)
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				return nil, fmt.Errorf("%w: %s: %w", report.ErrInvalid, location, err)
			}
			result.Blocks = append(result.Blocks, prepared)
		}
		pages = append(pages, result)
	}
	return pages, nil
}

type deckBindings struct {
	root                  *os.Root
	repo, project, assets string
	registry              model.JSONObject[string]
}

func (b deckBindings) prepare(ctx context.Context, block Block, location string) (report.DeckBlock, error) {
	result := report.DeckBlock{Kind: string(block.Kind), Location: location, Payload: block.Payload}
	var err error
	switch block.Kind {
	case Markdown:
		result.Payload, err = build.RenderStaticMarkdown(block.Payload)
	case HTML, CSS:
	case Render:
		result.Payload = ""
		result.Call, err = b.bind(ctx, block.Payload)
	default:
		err = fmt.Errorf("unsupported block kind %q", block.Kind)
	}
	return result, err
}

func isUnder(root, path string) bool {
	return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
}

func (b deckBindings) readWithin(directory, name string) ([]byte, error) {
	if err := dal.Local(name); err != nil {
		return nil, err
	}
	if err := dal.Local(directory); err != nil {
		return nil, err
	}
	directory = filepath.Clean(directory)
	if directory == "." || isUnder("build", directory) {
		return nil, fmt.Errorf("input directory %q overlaps the build tree", directory)
	}
	return dal.Read(b.root, filepath.Join(directory, name))
}
