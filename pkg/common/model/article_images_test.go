package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestArticleImageControlledYAML(t *testing.T) {
	const config = `
banner: {text: Banner, level: note}
article_images:
  "article:docs/sample.md":
    metadata: {copyright: " Studio ", tags: [], watermark: Mark}
    renders:
      - id: cover
        select: [banner.text, copyright, tags, watermark]
        sources: []
        target: generated/cover.png
        renderer: {executable: ./render}
`
	var parsed BuildConfig
	require.NoError(t, yaml.Unmarshal([]byte(config), &parsed))
	owner := parsed.ArticleImages["article:docs/sample.md"]
	require.Equal(t, "Studio", *owner.Metadata.Copyright)
	require.Equal(t, []string{}, *owner.Metadata.Tags)
	require.Equal(t, "required", owner.Renders[0].Failure)

	for _, test := range []struct{ name, from, to string }{
		{"unknown key", "watermark: Mark", "unrecognized: PRIVATE-VALUE"},
		{"duplicate key", "watermark: Mark", "watermark: Mark, watermark: PRIVATE-VALUE"},
		{"null value", "watermark: Mark", "watermark: null"},
		{"wrong type", "watermark: Mark", "watermark: 19"},
		{"duplicate normalized tag", "tags: []", "tags: [tag, ' tag ']"},
		{"wrong banner type", "text: Banner", "text: 19"},
		{"unknown selector", "banner.text, copyright", "PRIVATE-VALUE, copyright"},
		{"duplicate selector", "banner.text, copyright", "copyright, copyright"},
		{"alias", "text: Banner", "text: Banner, extra: &value PRIVATE-VALUE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := strings.Replace(config, test.from, test.to, 1)
			if test.name == "alias" {
				input = strings.Replace(input, "watermark: Mark", "watermark: *value", 1)
			}
			var decoded BuildConfig
			err := yaml.Unmarshal([]byte(input), &decoded)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "PRIVATE-VALUE")
		})
	}
}
