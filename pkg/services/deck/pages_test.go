package deck_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/deck"
)

func TestPageScopeAndSourceOrder(t *testing.T) {
	sources := []content.MarkdownSource{
		{Path: "10.md", Content: "---\r\ntitle: Deck\r\n---\r\n" +
			"```mf-slide\r\n{\"id\":\"overview\",\"title\":\"Shared title\"}\r\n```\r\n" +
			"> [!mf-private]\r\n> private\r\n\r\n# Ordinary heading\r\n"},
		{Path: "20.md", Content: "Continuation.\n" +
			"```mf-slide\n{\"id\":\"comparison\",\"title\":\"Shared title\"}\n```\n" +
			"```mf-css\n.grid {}\n```\n```mf-html\n<svg></svg>\n```\n" +
			"![Unavailable](missing.png)\n" +
			"```mf-slide\n{\"id\":\"trend\",\"title\":\"Trend\"}\n```\n" +
			"Before.\n```mf-render\n{\"renderer\":\"quarter-bars\"}\n```\nAfter.\n"},
	}

	all, err := deck.ParsePages(sources, "")
	require.NoError(t, err)
	require.Len(t, all.Pages, 3)
	require.Equal(t, []deck.PageMetadata{all.Pages[0].PageMetadata, all.Pages[1].PageMetadata, all.Pages[2].PageMetadata}, all.AllPages)
	require.Equal(t, "overview", all.Pages[0].ID)
	require.Equal(t, "comparison", all.Pages[1].ID)
	require.Equal(t, "trend", all.Pages[2].ID)
	require.Equal(t, all.Pages[0].Title, all.Pages[1].Title)
	require.Equal(t, deck.Location{Path: "10.md", StartLine: 4, EndLine: 6}, all.Pages[0].Source)
	require.Equal(t, deck.Location{Path: "10.md", StartLine: 10, EndLine: 10}, all.Pages[0].Blocks[0].Source)
	require.Equal(t, "# Ordinary heading\n", all.Pages[0].Blocks[0].Payload)
	require.Equal(t, deck.Location{Path: "20.md", StartLine: 1, EndLine: 1}, all.Pages[0].Blocks[1].Source)
	require.Equal(t, deck.CSS, all.Pages[1].Blocks[0].Kind)
	require.Equal(t, deck.HTML, all.Pages[1].Blocks[1].Kind)
	require.Equal(t, deck.Markdown, all.Pages[1].Blocks[2].Kind)
	require.Equal(t, "Before.\n", all.Pages[2].Blocks[0].Payload)
	require.Equal(t, deck.Block{
		Kind: deck.Render, Ordinal: 2, Source: deck.Location{Path: "20.md", StartLine: 16, EndLine: 18},
		Payload: "{\"renderer\":\"quarter-bars\"}\n",
	}, all.Pages[2].Blocks[1])
	require.Equal(t, "After.\n", all.Pages[2].Blocks[2].Payload)

	single, err := deck.ParsePages(sources, "trend")
	require.NoError(t, err)
	require.Equal(t, all.AllPages, single.AllPages)
	require.Equal(t, all.Pages[2:], single.Pages)
	_, err = deck.ParsePages(sources, "unknown")
	require.ErrorContains(t, err, "unknown")
	require.ErrorContains(t, err, "overview, comparison, trend")
}

func TestTopLevelPageFences(t *testing.T) {
	body := "```mf-slide\n{\"id\":\"first\",\"title\":\"First\"}\n```\n" +
		"\n> ```mf-slide\n> quoted\n> ```\n\n" +
		"- Example\n  ```mf-slide\n  listed\n  ```\n\n" +
		"````markdown\n```mf-slide\nexample\n```\n````\n\n" +
		"    ```mf-slide\n    indented\n    ```\n\n" +
		"```\nplain code fence\n```\n\n" +
		"```mf-slide example\nordinary info string\n```\n"
	result, err := deck.ParsePages([]content.MarkdownSource{{Path: "example.md", Content: body +
		"~~~mf-slide\n{\"id\":\"last\",\"title\":\"Last\"}\n~~~"}}, "")
	require.NoError(t, err)
	require.Len(t, result.Pages, 2)
	require.Equal(t, "first", result.Pages[0].ID)
	require.Equal(t, "last", result.Pages[1].ID)
	require.Len(t, result.Pages[0].Blocks, 1)
	require.Equal(t, body[len("```mf-slide\n{\"id\":\"first\",\"title\":\"First\"}\n```\n\n"):], result.Pages[0].Blocks[0].Payload)
}

func TestInvalidDeckStructure(t *testing.T) {
	first := "```mf-slide\n{\"id\":\"intro\",\"title\":\"Intro\"}\n```\n"
	tests := []struct{ name, body, want string }{
		{"preamble", "ordinary text\n" + first, "before the first page"},
		{"implicit heading", "# Heading", "before the first page"},
		{"empty", "\n", "no pages"},
		{"invalid ID", "```mf-slide\n{\"id\":\"Bad\",\"title\":\"Title\"}\n```", "invalid page ID"},
		{"empty title", "```mf-slide\n{\"id\":\"good\",\"title\":\" \"}\n```", "non-empty title"},
		{"duplicate field", "```mf-slide\n{\"id\":\"one\",\"id\":\"two\",\"title\":\"Title\"}\n```", "duplicate page field"},
		{"unknown field", "```mf-slide\n{\"id\":\"one\",\"Title\":\"Title\"}\n```", "unknown page field"},
		{"extra JSON", "```mf-slide\n{\"id\":\"one\",\"title\":\"Title\"} {}\n```", "one JSON object"},
		{"unclosed", first + "```mf-html\n<div>\n", "unclosed mf-html fence"},
		{"empty declaration", "```mf-slide\n```", "one JSON object"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := deck.ParsePages([]content.MarkdownSource{{Path: "example.md", Content: test.body}}, "")
			require.ErrorContains(t, err, test.want)
		})
	}

	_, err := deck.ParsePages([]content.MarkdownSource{
		{Path: "first.md", Content: first},
		{Path: "second.md", Content: "\n" + first},
	}, "intro")
	require.ErrorContains(t, err, "duplicate page ID")
	require.ErrorContains(t, err, "first.md:1")
	require.ErrorContains(t, err, "second.md:2")
}

func TestLoadPagesUsesRegisteredOutputSources(t *testing.T) {
	project := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		target := filepath.Join(project, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(body), 0o600))
	}
	slide := func(id string) string {
		return "```mf-slide\n{\"id\":\"" + id + "\",\"title\":\"Title\"}\n```\n"
	}
	write("mind.yaml", "schema: '1'\ncontent_layout: category\nminds: {annual: {}}\n")
	const dir = "outputs/annual/slides/"
	write(dir+"20-last.md", slide("last")+"Last page.\n")
	write(dir+"10-first.md", slide("first")+"<!-- mf-feedback:\nprivate note\n-->\nFirst page.\n")
	write(dir+"15-private.md", "---\nmind-forge-visibility: private\n---\n"+slide("first")+"Private page.\n")
	hidden := "---\n'mind-forge-visibility': private # internal\n---\n" + slide("hidden") + "Hidden page.\n"
	write(dir+"16-notes.md", hidden)
	write("outputs/other/slides.md", slide("other"))
	item, result, err := deck.LoadPages(t.Context(), project, project, "annual::slides", "")
	require.NoError(t, err)
	require.Equal(t, "slides", item.Name)
	require.Len(t, result.AllPages, 2)
	require.Equal(t, "first", result.AllPages[0].ID)
	require.Equal(t, "last", result.AllPages[1].ID)
	require.Equal(t, "First page.\n", result.Pages[0].Blocks[0].Payload)
	require.Equal(t, deck.Location{Path: dir + "10-first.md", StartLine: 7, EndLine: 7}, result.Pages[0].Blocks[0].Source)

	_, _, err = deck.LoadPages(t.Context(), project, project, "slides", "")
	require.ErrorContains(t, err, "ambiguous selector")

	require.NoError(t, os.Rename(filepath.Join(project, dir+"20-last.md"), filepath.Join(project, dir+"05-last.md")))
	_, reordered, err := deck.LoadPages(t.Context(), project, project, "annual::slides", "")
	require.NoError(t, err)
	require.Equal(t, "last", reordered.AllPages[0].ID)
	require.Equal(t, "first", reordered.AllPages[1].ID)
	require.Equal(t, result.Pages[0].Blocks, reordered.Pages[1].Blocks)

	write(dir+"00-title.md", hidden)
	_, _, err = deck.LoadPages(t.Context(), project, project, "annual::slides", "")
	require.ErrorContains(t, err, "the first source cannot be marked mind-forge-visibility: private")
}
