package preview

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompareBlocksPreservesBothReadingOrders(t *testing.T) {
	left := []string{"heading", "old", "removed", "anchor", "ending"}
	right := []string{"heading", "new", "anchor", "inserted", "ending"}
	blocks, err := compareBlocks(t.Context(), left, right)
	require.NoError(t, err)
	var kinds, actualLeft, actualRight []string
	for _, block := range blocks {
		kinds = append(kinds, block.Kind)
		if block.BaseHTML != nil {
			actualLeft = append(actualLeft, *block.BaseHTML)
		}
		if block.TargetHTML != nil {
			actualRight = append(actualRight, *block.TargetHTML)
		}
	}
	require.Equal(t, []string{"retained", "modified", "deleted", "retained", "added", "retained"}, kinds)
	require.Equal(t, left, actualLeft)
	require.Equal(t, right, actualRight)
}

func TestResourceRewritingUsesSourceDirectoryAndContainsPaths(t *testing.T) {
	rewrite := (&Source{Path: "docs/daily/notes.md"}).rewrite("/key/resources/")
	require.Equal(t, "/key/resources/docs/picture%20one.png?x=2#size", rewrite("../picture%20one.png?x=2#size"))
	require.Equal(t, "about:invalid", rewrite("../../../outside.png"))
	require.Equal(t, "about:invalid", rewrite("../../%2Egit/config"))
	require.Equal(t, "about:invalid", rewrite("/absolute.png"))
	require.Equal(t, "https://example.com/picture.png", rewrite("https://example.com/picture.png"))
	require.Equal(t, "#heading", rewrite("#heading"))
}
