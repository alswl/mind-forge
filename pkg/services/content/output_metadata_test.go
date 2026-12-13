package content

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOutputMetadataUsesEachAuthoredSource(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\ncontent_layout: category\n")
	base := "outputs/brief/"
	header := "---\r\nlabel: north\r\ntags: [weekly, draft]\r\nnested:\r\n  summary: |\r\n    first\r\n    second\r\n---\r\n"
	body := "# Title\n\n---\n\n```yaml\n---\nlabel: [broken\n---\n```\n"
	putContent(t, project, base+"single.md", header+body)
	putContent(t, project, base+"multi/02-section.md", "---\nlabel: south\n---\n"+body)
	putContent(t, project, base+"multi/01-opening.md", header+body)
	putContent(t, project, base+"multi/03-extra.md", body)
	putContent(t, project, base+"multi/notes.txt", "unrelated")

	single, err := ResolveOutput(project, project, "::brief::single")
	require.NoError(t, err)
	view, err := ReadOutputMetadata(t.Context(), project, single)
	require.NoError(t, err)
	north := map[string]any{
		"label": "north", "tags": []any{"weekly", "draft"},
		"nested": map[string]any{"summary": "first\nsecond\n"},
	}
	require.Equal(t, []OutputSourceMetadata{{Path: base + "single.md", FrontMatter: north}}, view.Sources)

	multi, err := ResolveOutput(project, project, "::brief::multi")
	require.NoError(t, err)
	view, err = ReadOutputMetadata(t.Context(), project, multi)
	require.NoError(t, err)
	require.Equal(t, []OutputSourceMetadata{
		{Path: base + "multi/01-opening.md", FrontMatter: north},
		{Path: base + "multi/02-section.md", FrontMatter: map[string]any{"label": "south"}},
		{Path: base + "multi/03-extra.md"},
	}, view.Sources)

	putContent(t, project, base+"multi/02-section.md", "---\nlabel: [broken\n---\n"+body)
	putContent(t, project, base+"multi/03-extra.md", "---\n- unsupported root\n---\n"+body)
	_, err = ReadOutputMetadata(t.Context(), project, multi)
	require.ErrorContains(t, err, base+"multi/02-section.md: invalid YAML front matter")
	require.ErrorContains(t, err, base+"multi/03-extra.md: YAML front matter must be a mapping")
}
