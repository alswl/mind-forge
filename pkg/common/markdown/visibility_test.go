package markdown

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBlockVisibilityMatchesYAMLMetadata(t *testing.T) {
	for _, header := range []string{
		`"mind-forge-visibility": private`,
		`'mind-forge-visibility' : "private" # author notes`,
		`mind-forge-visibility: private # author notes`,
		`{title: Note, mind-forge-visibility: private}`,
		"mode: &mode private\nmind-forge-visibility: *mode",
		"nested: {mind-forge-visibility: private}",
		`"mind-forge-visibility": public`,
	} {
		t.Run(header, func(t *testing.T) {
			source := "---\n" + header + "\n---\nBody\n"
			fields, err := ParseFrontMatter(source)
			require.NoError(t, err)
			want, present := fields["mind-forge-visibility"]
			if !present {
				want = "public"
			}
			visibility, err := BlockVisibility(source)
			require.NoError(t, err)
			require.Equal(t, want, visibility)
		})
	}
}

func TestBlockVisibilityRejectsInvalidOrConflictingMetadata(t *testing.T) {
	for _, header := range []string{
		`"mind-forge-visibility": hidden`,
		`"mind-forge-visibility": true`,
		`"mind-forge-visibility": null`,
		`"mind-forge-visibility": [public]`,
		"metadata:\n  mind-forge-visibility: private\nmind-forge-visibility: public",
		"summary: |\n  mind-forge-visibility: private",
	} {
		t.Run(header, func(t *testing.T) {
			visibility, err := BlockVisibility("---\n" + header + "\n---\nBody\n")
			require.ErrorContains(t, err, "mind-forge-visibility")
			require.Empty(t, visibility)
		})
	}
}

func TestVisibilityRequiresCompleteLeadingFrontMatter(t *testing.T) {
	cases := []struct {
		body, want string
		fails      bool
	}{
		{"# Title\n", "public", false},
		{"---\nmind-forge-visibility: private\n---\n# Title\n", "private", false},
		{"---\r\nmind-forge-visibility: 'public'\r\n---\r\n", "public", false},
		{"---\n\u2003mind-forge-visibility: private\n---\n", "private", false},
		{"---\n\u2003mind-forge-visibility: private # note\n---\n", "private", false},
		{"---\nlegacy: [broken\n---\n", "public", false},
		{"---\nmind-forge-visibility: private\n", "public", false},
		{"---\nmind-forge-visibility: PRIVATE\n---\n", "", true},
	}
	for _, c := range cases {
		got, err := BlockVisibility(c.body)
		if got != c.want || (err != nil) != c.fails {
			t.Errorf("%q: %s %v", c.body, got, err)
		}
	}
}
