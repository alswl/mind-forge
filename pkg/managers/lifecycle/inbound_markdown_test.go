package lifecycle

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRewriteInboundMarkdownUsesParsedDestinations(t *testing.T) {
	source := "---\r\nlabel: '[x](old.md)'\r\n---\r\n" +
		"[inline](<./old.md#intro> \"title\") [ref][one] [decoy](else/old.md)\r\n\r\n" +
		"> [one]: old.md?view=1#section 'keep'\r\n\r\n" +
		"`[inline code](old.md)` [[old.md]] <a href=\"old.md\">raw</a> [site](/old.md)\r\n\r\n" +
		"~~~md\r\n[example](old.md)\r\n~~~\r\n\r\n" +
		"| Name | Target |\r\n| --- | --- |\r\n| Table | [x](old.md) |\r\n\r\n" +
		"[encoded](old.md&#35;encoded) [escaped](old.md\\#escaped) [final](%6Fld.md#last)"
	want := strings.NewReplacer(
		"<./old.md#intro>", "<new.md#intro>",
		"]: old.md?view=1", "]: new.md?view=1",
		"| [x](old.md)", "| [x](new.md)",
		"old.md&#35;encoded", "new.md&#35;encoded",
		"old.md\\#escaped", "new.md\\#escaped",
		"%6Fld.md#last", "new.md#last",
	).Replace(source)
	got, changes, err := RewriteInboundMarkdown(source, "alpha/notes.md", "alpha/notes.md", map[string]string{"alpha/old.md": "alpha/new.md"})
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, []LinkChange{
		{Old: "./old.md#intro", New: "new.md#intro"},
		{Old: "old.md?view=1#section", New: "new.md?view=1#section"},
		{Old: "old.md", New: "new.md"},
		{Old: "old.md&#35;encoded", New: "new.md&#35;encoded"},
		{Old: "old.md\\#escaped", New: "new.md\\#escaped"},
		{Old: "%6Fld.md#last", New: "new.md#last"},
	}, changes)
}
