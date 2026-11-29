package content

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFeedbackProjectsOriginalQuoteAndExactCurrentLocations(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\ncontent_layout: bundle\n")
	prefix := "idea/outputs/"
	quote := "The pilot cut the wait in half."
	thread := "> [!mf-private] Feedback\n> - [x] FB-001 — Check the cohorts.\n>   - Anchor: " + quote + "\n>   - Agent (2026-01-01): Removed the mixed comparison.\n"
	putContent(t, project, prefix+"sibling.md", quote+"\n\n"+thread)
	putContent(t, project, prefix+"draft/01-title.md", "# Wait report\n\n"+quote+"\n")
	path := prefix + "draft/02-private.md"
	source := "---\nmind-forge-visibility: private\n---\n" + quote + "\n\n" + thread
	putContent(t, project, path, source)
	item, err := ResolveOutput(project, project, "::idea::draft")
	require.NoError(t, err)
	read := func() FeedbackView {
		t.Helper()
		view, err := ReadOutputFeedback(t.Context(), project, item)
		require.NoError(t, err)
		require.Equal(t, item, view.Output)
		return view.Feedback
	}
	view := read()
	require.Equal(t, "found", view.Status)
	require.Len(t, view.Threads, 1)
	found := view.Threads[0]
	require.Equal(t, "FB-001", found.ID)
	require.Equal(t, "resolved", found.State)
	require.Equal(t, "Check the cohorts.", found.Request)
	require.Equal(t, []string{"Agent (2026-01-01): Removed the mixed comparison."}, found.Replies)
	require.Equal(t, HandoffLocation{filepath.Join(project, path), 7, 9}, found.Location)
	require.Equal(t, FeedbackAnchor{quote, "exact", []HandoffLocation{{filepath.Join(project, prefix+"draft/01-title.md"), 3, 3}}}, found.Anchor)
	actual, err := os.ReadFile(filepath.Join(project, path))
	require.NoError(t, err)
	require.Equal(t, source, string(actual))

	putContent(t, project, prefix+"draft/01-title.md", "# Wait report\n\nNo comparable baseline.\n")
	view = read()
	require.Equal(t, FeedbackAnchor{quote, "missing", []HandoffLocation{}}, view.Threads[0].Anchor)
	putContent(t, project, prefix+"draft/03-extra.md", quote+"\n"+quote+"\n\n"+thread)
	view = read()
	require.Equal(t, "ambiguous", view.Status)
	require.Len(t, view.Threads, 2)
	require.Equal(t, "ambiguous", view.Threads[0].Anchor.Status)
	require.Len(t, view.Threads[0].Anchor.Locations, 2)
}
