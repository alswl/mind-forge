package markdown

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCollectionPreservesSamePageAnchorsAndMarkdownLabels(t *testing.T) {
	rows, err := ParseCollection([]byte("[**First**](https://example.test/page_(draft)#L1) First finding.\r\n- [Second](https://example.test/page_(draft)#L2) Another finding.\r\n"))
	require.NoError(t, err)
	require.Equal(t, []CollectionLink{
		{Label: "First", URL: "https://example.test/page_(draft)#L1", Description: "First finding."},
		{Label: "Second", URL: "https://example.test/page_(draft)#L2", Description: "Another finding."},
	}, rows)
	for _, input := range []string{
		"[A](https://example.test) missing [B](https://other.test)",
		"[A](https://example.test)",
		"  - [A](https://example.test) Nested.",
		"[A][ref] A note.\n[ref]: https://example.test",
		"[A](https://example.test/#one) One.\n[A](https://example.test/#one) Duplicate.",
	} {
		_, err := ParseCollection([]byte(input))
		require.Error(t, err, input)
	}
}
