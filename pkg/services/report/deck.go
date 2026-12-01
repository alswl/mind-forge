package report

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type DeckRow struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type DeckCall struct {
	Implementation string    `json:"implementation"`
	Series         []DeckRow `json:"series"`
	Mark           string    `json:"mark,omitempty"`
	Caption        string    `json:"caption,omitempty"`
}

type DeckBlock struct {
	Kind     string            `json:"kind"`
	Location string            `json:"location"`
	Payload  string            `json:"payload,omitempty"`
	Call     *DeckCall         `json:"call,omitempty"`
	Assets   map[string]string `json:"assets,omitempty"`
}

type DeckPage struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Blocks []DeckBlock `json:"blocks"`
}

type DeckFragment struct {
	ID        string `json:"id"`
	HTML      string `json:"html"`
	CSS       string `json:"css"`
	ScreenCSS string `json:"screenCSS"`
}

// RenderDeck runs the embedded fragment worker contract using a private stage.
func RenderDeck(ctx context.Context, worker Worker, pages []DeckPage) ([]DeckFragment, error) {
	body, err := runDeck(ctx, worker, pages, "", "")
	if err != nil {
		return nil, err
	}
	var fragments []DeckFragment
	if err := json.Unmarshal(body, &fragments); err != nil {
		return nil, fmt.Errorf("%w: invalid deck fragments: %w", ErrUnavailable, err)
	}
	if len(fragments) != len(pages) {
		return nil, fmt.Errorf("%w: wrong deck fragment count", ErrUnavailable)
	}
	for i, fragment := range fragments {
		if fragment.ID != pages[i].ID || fragment.HTML == "" {
			return nil, fmt.Errorf("%w: invalid deck fragment for page %q", ErrUnavailable, pages[i].ID)
		}
	}
	return fragments, nil
}

// DeckResources returns the local resource URLs for each page and block.
func DeckResources(ctx context.Context, worker Worker, pages []DeckPage) ([][][]string, error) {
	body, err := runDeck(ctx, worker, pages, "assets", "")
	if err != nil {
		return nil, err
	}
	var resources [][][]string
	if err := json.Unmarshal(body, &resources); err != nil {
		return nil, fmt.Errorf("%w: invalid deck resources: %w", ErrUnavailable, err)
	}
	if len(resources) != len(pages) {
		return nil, fmt.Errorf("%w: wrong deck resource page count", ErrUnavailable)
	}
	for i, page := range resources {
		if len(page) != len(pages[i].Blocks) {
			return nil, fmt.Errorf("%w: wrong deck resource block count for page %q", ErrUnavailable, pages[i].ID)
		}
	}
	return resources, nil
}

func DeckDocument(ctx context.Context, worker Worker, pages []DeckPage, title string) ([]byte, error) {
	return runDeck(ctx, worker, pages, "document", title)
}

func runDeck(ctx context.Context, worker Worker, pages []DeckPage, mode, title string) ([]byte, error) {
	if worker == nil {
		return nil, fmt.Errorf("%w: no worker configured", ErrUnavailable)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "mf-deck-render-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	stage := filepath.Join(scratch, "deck.out")
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return nil, err
	}
	result := Result{Protocol: Protocol, Renderer: "builtin/deck", View: "deck"}
	job := Job{Protocol: Protocol, WorkDir: scratch, Stage: stage, Deck: pages, DeckMode: mode, DeckTitle: title,
		Renderer: Module{ID: result.Renderer}, View: result.View}
	if err := (Service{Worker: worker}).run(ctx, job, result); err != nil {
		return nil, err
	}
	body, err := os.ReadFile(stage)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("%w: empty deck worker result", ErrUnavailable)
	}
	return body, nil
}
