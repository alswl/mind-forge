package deck_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alswl/mind-forge/pkg/services/deck"
	"github.com/alswl/mind-forge/pkg/services/report"
)

const deckProject = "schema: '1'\ncontent_layout: category\nlayout: {assets: media}\n" +
	"deck:\n  renderers:\n    quarter-bars: builtin/bar-chart-v1\n"

func TestPrepareRenderBindsSelectedPageSnapshots(t *testing.T) {
	project := t.TempDir()
	writeDeckFile(t, project, "mind.yaml", []byte(deckProject))
	writeDeckFile(t, project, "data/deliveries.json", []byte(`[{"label":"Q1","value":4},{"label":"Q2","value":6}]`))
	mark := pngMark(t, color.Black)
	writeDeckFile(t, project, "media/quarter.png", mark)
	writeDeckFile(t, project, "outputs/annual/note.md", []byte("---\ntitle: Note\n---\nPublic caption.\n\n> [!mf-private]\n> Hidden.\n<!-- mf-feedback: hidden -->\n"))
	const bound = `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/deliveries.json"},"mark":{"asset":"quarter.png"},"caption":{"output":"annual::note"}}}`
	const missing = `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/missing.json"}}}`
	writeDeckFile(t, project, "outputs/annual/slides.md", []byte(
		renderSlide("unused", renderFence(missing))+
			renderSlide("trend", "**Before**\n"+renderFence(bound)+"<em>After</em>\n")))
	_, selection, err := deck.LoadPages(t.Context(), project, project, "annual::slides", "trend")
	require.NoError(t, err)
	prepared, err := deck.PrepareRender(t.Context(), project, project, selection)
	require.NoError(t, err)
	require.Len(t, prepared, 1)
	blocks := prepared[0].Blocks
	require.Len(t, blocks, 3)
	require.Equal(t, "<p><strong>Before</strong></p>\n", blocks[0].Payload)
	require.Equal(t, "outputs/annual/slides.md:11: page trend, block 2 (mf-render)", blocks[1].Location)
	require.Equal(t, &report.DeckCall{
		Implementation: "builtin/bar-chart-v1",
		Series:         []report.DeckRow{{Label: "Q1", Value: 4}, {Label: "Q2", Value: 6}},
		Mark:           "data:image/png;base64," + base64.StdEncoding.EncodeToString(mark),
		Caption:        "Public caption.",
	}, blocks[1].Call)
	require.Contains(t, blocks[2].Payload, "&lt;em&gt;After&lt;/em&gt;")

	nextMark := pngMark(t, color.White)
	writeDeckFile(t, project, "data/deliveries.json", []byte(`[{"label":"Q1","value":7}]`))
	writeDeckFile(t, project, "media/quarter.png", nextMark)
	writeDeckFile(t, project, "outputs/annual/note.md", []byte("Updated caption.\n"))
	updated, err := deck.PrepareRender(t.Context(), project, project, selection)
	require.NoError(t, err)
	require.Equal(t, blocks[0], updated[0].Blocks[0])
	require.Equal(t, blocks[2], updated[0].Blocks[2])
	require.Equal(t, &report.DeckCall{
		Implementation: "builtin/bar-chart-v1",
		Series:         []report.DeckRow{{Label: "Q1", Value: 7}},
		Mark:           "data:image/png;base64," + base64.StdEncoding.EncodeToString(nextMark),
		Caption:        "Updated caption.",
	}, updated[0].Blocks[1].Call)

	_, selection, err = deck.LoadPages(t.Context(), project, project, "annual::slides", "")
	require.NoError(t, err)
	_, err = deck.PrepareRender(t.Context(), project, project, selection)
	require.ErrorIs(t, err, report.ErrInvalid)
	require.ErrorContains(t, err, "outputs/annual/slides.md:4: page unused, block 1 (mf-render)")
	require.ErrorContains(t, err, "input series: data/missing.json")
}

func TestPrepareRenderRejectsInvalidBindings(t *testing.T) {
	project := t.TempDir()
	writeDeckFile(t, project, "mind.yaml", []byte(deckProject+"    unchecked: local/script.js\n"))
	writeDeckFile(t, project, "data/bad.json", []byte(`[{"label":"Q","value":null}]`))
	writeDeckFile(t, project, "data/good.json", []byte(`[{"label":"Q","value":2}]`))
	require.NoError(t, os.Mkdir(filepath.Join(project, "media"), 0o755))
	require.NoError(t, os.Symlink("../data/good.json", filepath.Join(project, "media", "alias.png")))
	for _, test := range []struct{ name, call, message string }{
		{"unknown renderer", `{"renderer":"other","inputs":{}}`, `unknown renderer "other"`},
		{"unsupported implementation", `{"renderer":"unchecked","inputs":{}}`, "unsupported registered implementation"},
		{"missing key", `{"renderer":"quarter-bars","inputs":{}}`, "missing input series"},
		{"unknown key", `{"renderer":"quarter-bars","inputs":{"extra":{"data":"x"}}}`, `unknown field "extra"`},
		{"duplicate key", `{"renderer":"quarter-bars","inputs":{"series":{},"series":{}}}`, `duplicate field "series"`},
		{"wrong kind", `{"renderer":"quarter-bars","inputs":{"series":{"asset":"chart.json"}}}`, `unknown field "asset"`},
		{"invalid rows", `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/bad.json"}}}`, "row 1: value must be a finite number"},
		{"data traversal", `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/../mind.yaml"}}}`, "parent traversal"},
		{"asset traversal", `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/good.json"},"mark":{"asset":"../mind.yaml"}}}`, "input mark"},
		{"asset symlink", `{"renderer":"quarter-bars","inputs":{"series":{"data":"data/good.json"},"mark":{"asset":"alias.png"}}}`, "symlinks are not supported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			selection := deck.Selection{Pages: []deck.Page{{
				PageMetadata: deck.PageMetadata{ID: "test"},
				Blocks:       []deck.Block{{Kind: deck.Render, Source: deck.Location{Path: "slides.md", StartLine: 8}, Ordinal: 2, Payload: test.call}},
			}}}
			_, err := deck.PrepareRender(t.Context(), project, project, selection)
			require.ErrorIs(t, err, report.ErrInvalid)
			require.ErrorContains(t, err, "slides.md:8: page test, block 2 (mf-render)")
			require.ErrorContains(t, err, test.message)
		})
	}
	writeDeckFile(t, project, "mind.yaml", []byte(deckProject+"    quarter-bars: builtin/bar-chart-v1\n"))
	_, err := deck.PrepareRender(t.Context(), project, project, deck.Selection{})
	require.ErrorContains(t, err, "quarter-bars")
	require.ErrorContains(t, err, "already defined")
}

func writeDeckFile(t *testing.T, project, name string, body []byte) {
	t.Helper()
	path := filepath.Join(project, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, body, 0o600))
}

func pngMark(t *testing.T, pixel color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, pixel)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func renderSlide(id, body string) string {
	return "```mf-slide\n{\"id\":\"" + id + "\",\"title\":\"Title\"}\n```\n" + body
}

func renderFence(body string) string {
	return "```mf-render\n" + body + "\n```\n"
}
