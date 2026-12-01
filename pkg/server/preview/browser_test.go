package preview

import (
	"bytes"
	"testing"

	core "github.com/alswl/mind-forge/pkg/services/preview"
	"github.com/stretchr/testify/require"
)

func TestBrowserAcceptsExplicitHTML(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   bool
	}{
		{"text/html,application/xhtml+xml,*/*;q=0.8", true},
		{"application/json,text/html;q=0.5", true},
		{"", false},
		{"*/*", false},
		{"text/html;q=0,application/json", false},
		{"text/html;q=bogus", false},
	} {
		require.Equal(t, tc.want, acceptsHTML(tc.header), tc.header)
	}
}

func TestBrowserReaderEscapesLabelsAndShowsBothSides(t *testing.T) {
	page := browserPage{
		Path: "<img src=bad onerror=bad>", Home: "/key/", HasHistory: true, Requested: true,
		Problem: "<script>bad()</script>",
	}
	commit := core.Version{ID: "0123456789abcdef", Kind: "commit"}
	tree := core.Version{ID: "worktree", Kind: "worktree"}
	page.Bases = options([]core.Version{commit}, commit.ID)
	page.Targets = options([]core.Version{tree, commit}, tree.ID)
	before, after := "<p>Old <em>wording</em></p>", "<p>New wording</p>"
	page.setComparison(core.Comparison{Base: commit, Target: tree, Blocks: []core.Block{
		{Kind: "retained", TargetHTML: &before},
		{Kind: "modified", BaseHTML: &before, TargetHTML: &after},
		{Kind: "deleted", BaseHTML: &before},
		{Kind: "added", TargetHTML: &after},
	}})
	var body bytes.Buffer
	require.NoError(t, reader.Execute(&body, page))
	rendered := body.String()
	for _, text := range []string{
		`action="/key/"`, `value="0123456789abcdef" selected`, `>0123456789ab</option>`, `value="worktree" selected`,
		`&lt;img src=bad onerror=bad&gt;`, `&lt;script&gt;bad()&lt;/script&gt;`,
		`data-change="retained"`, `>Modified</h2>`, `>Deleted</h2>`, `>Added</h2>`,
		`>Before</p>`, `>After</p>`, before, after,
	} {
		require.Contains(t, rendered, text)
	}
	require.NotContains(t, rendered, "<script>bad()")
}

func TestUnavailableSelectionRequiresAnExplicitChoice(t *testing.T) {
	choices := options([]core.Version{{ID: "abcd", Kind: "commit"}}, "missing")
	require.Len(t, choices, 2)
	require.False(t, choices[0].Selected)
	require.Equal(t, versionOption{Label: "Unavailable selection", Selected: true, Unavailable: true}, choices[1])
}
