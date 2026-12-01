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
	Kind     string    `json:"kind"`
	Location string    `json:"location"`
	Payload  string    `json:"payload,omitempty"`
	Call     *DeckCall `json:"call,omitempty"`
}

type DeckPage struct {
	ID     string      `json:"id"`
	Blocks []DeckBlock `json:"blocks"`
}

type DeckFragment struct {
	ID   string `json:"id"`
	HTML string `json:"html"`
	CSS  string `json:"css"`
}

// RenderDeck runs the embedded fragment worker contract using a private stage.
func RenderDeck(ctx context.Context, worker Worker, pages []DeckPage) ([]DeckFragment, error) {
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
	stage := filepath.Join(scratch, "fragments.json")
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return nil, err
	}
	result := Result{Protocol: Protocol, Renderer: "builtin/deck", View: "deck"}
	job := Job{Protocol: Protocol, WorkDir: scratch, Stage: stage, Deck: pages,
		Renderer: Module{ID: result.Renderer}, View: result.View}
	if err := (Service{Worker: worker}).run(ctx, job, result); err != nil {
		return nil, err
	}
	body, err := os.ReadFile(stage)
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
