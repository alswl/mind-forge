package store

import (
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/stretchr/testify/require"
)

func TestIndexSectionPreservesDashPrefixedSibling(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		prefix := "schema: '1'" + nl
		terms := strings.Join([]string{"terms:", "- term: Old", "- term: Other", ""}, nl)
		suffix := strings.ReplaceAll("\n# keep\n-custom: |\n  terms: unchanged\n  ...\n", "\n", nl)
		raw := prefix + terms + suffix
		doc, err := DecodeIndex([]byte(raw), "mind-index.yaml", false)
		require.NoError(t, err)
		updated := doc.Value
		updated.Terms = nil
		got, rewritten, err := doc.RenderWithSections(updated)
		require.NoError(t, err)
		require.Equal(t, []string{"terms"}, rewritten)
		require.Equal(t, prefix+suffix, string(got))
	}
}

func TestIndexSectionKeepsReferencesToAnchoredKeys(t *testing.T) {
	doc, err := DecodeIndex([]byte("schema: '1'\n&k terms: []\nmeta: *k\n"), "mind-index.yaml", false)
	require.NoError(t, err)
	updated := doc.Value
	updated.Terms = &[]model.Term{{Term: "New"}}
	raw, err := doc.Render(updated)
	require.NoError(t, err)
	result, err := ParseYAML(raw)
	require.NoError(t, err)
	var data struct{ Meta string }
	require.NoError(t, result.DecodeMapping(&data))
	require.Equal(t, "terms", data.Meta)
}

func TestSectionMatchesAliasKeysByResolvedName(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"unrelated", "name: &terms opaque\n*terms : keep\n", "name: &terms opaque\n*terms : keep\nterms: []\n"},
		{"existing", "name: &key terms\n*key : [old]\n", "name: &key terms\nterms: []\n"},
		{"dependent", "terms: [&tag custom]\n*tag : keep\n", "terms: []\ncustom: keep\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := ParseYAML([]byte(tc.raw))
			require.NoError(t, err)
			got, err := doc.ReplaceProtectedSection("terms", []byte("terms: []\n"))
			require.NoError(t, err)
			require.Equal(t, tc.want, string(got))
			reopened, err := ParseYAML(got)
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, reopened.DecodeMapping(&fields))
			require.Empty(t, fields["terms"])
		})
	}
}

func TestIndexSectionInsertsBeforeDocumentEnd(t *testing.T) {
	for _, tail := range []string{"...", "... # end\r\n# footer\r\n", "...\t# end\r\n"} {
		prefix := "schema: '1'\r\n...custom: 'retained'\r\n"
		doc, err := DecodeIndex([]byte(prefix+tail), "mind-index.yaml", false)
		require.NoError(t, err)
		updated := doc.Value
		updated.Terms = &[]model.Term{{Term: "New"}}
		got, err := doc.Render(updated)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(string(got), prefix+"terms:\r\n"), "%q", got)
		require.True(t, strings.HasSuffix(string(got), tail), "%q", got)
		require.NotContains(t, strings.ReplaceAll(string(got), "\r\n", ""), "\n")
		reopened, err := DecodeIndex(got, "mind-index.yaml", false)
		require.NoError(t, err)
		require.NotNil(t, reopened.Value.Terms)
		require.Len(t, *reopened.Value.Terms, 1)
		require.Equal(t, "New", (*reopened.Value.Terms)[0].Term)
	}
}

func TestIndexSectionReplacesMixedQuotedDuplicates(t *testing.T) {
	raw := "schema: '1'\nterms: []\n# opaque\nplugin: { keep: 'as-is' }\n\"terms\": [{term: Old}]\n"
	doc, err := DecodeIndex([]byte(raw), "mind-index.yaml", false)
	require.NoError(t, err)
	updated := doc.Value
	updated.Terms = &[]model.Term{{Term: "New"}}
	got, rewritten, err := doc.RenderWithSections(updated)
	require.NoError(t, err)
	require.Equal(t, []string{"terms"}, rewritten)
	require.Contains(t, string(got), "schema: '1'\n# opaque\nplugin: { keep: 'as-is' }\n")
	reopened, err := DecodeIndex(got, "mind-index.yaml", false)
	require.NoError(t, err)
	require.Empty(t, reopened.Warnings)
	require.NotNil(t, reopened.Value.Terms)
	require.Len(t, *reopened.Value.Terms, 1)
	require.Equal(t, "New", (*reopened.Value.Terms)[0].Term)
}

func TestIndexSectionPreservesAliasWhenRetiringLegacyFiles(t *testing.T) {
	raw := "schema: '1'\n'files': &legacy\n  notes.md: {type: markdown}\ncustom: *legacy\n"
	doc, err := DecodeIndex([]byte(raw), "mind-index.yaml", false)
	require.NoError(t, err)
	updated := doc.Value
	updated.Sources = nil
	got, rewritten, err := doc.RenderWithSections(updated)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"files", "custom"}, rewritten)
	reopened, err := ParseYAML(got)
	require.NoError(t, err)
	var data map[string]any
	require.NoError(t, reopened.DecodeMapping(&data))
	require.NotContains(t, data, "files")
	require.Equal(t, map[string]any{"notes.md": map[string]any{"type": "markdown"}}, data["custom"])
}
