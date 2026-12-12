package markdown

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalImageTargetsOnlyReadsUsedMarkdownImages(t *testing.T) {
	body := "---\nexample: '![front](../assets/front.png)'\n---\n\n" +
		"![one](../assets/one%20photo.png?size=small#top)\n" +
		"![reference][used]\n\n[used]: ../assets/two.png\n[unused]: ../assets/unused.png\n\n" +
		"[plain link](../assets/link.png)\n`![inline code](../assets/code.png)`\n\n" +
		"```md\n![fenced](../assets/fence.png)\n```\n\n" +
		"> [!mf-private] Handoff\n> Decision: ![private](../assets/private.png)\n\n" +
		"<img src=\"../assets/html.png\">\n\n![external](https://example.invalid/external.png)\n" +
		"![absolute](/assets/absolute.png)\n![data](data:image/png;base64,AAAA)\n"
	require.Equal(t, []string{"assets/one photo.png", "assets/two.png"}, LocalImageTargets(body, "build/note.md"))
}
