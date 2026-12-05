package preview

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/stretchr/testify/require"
)

func TestFilePreviewPublishesOnlyReferencedResourcesForItsMode(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "drafts"), 0755))
	const raw = "# Public example\n\n![Sample](../photo%20one.png)\n\n" +
		"[Local download](../attachment.txt?mode=1#page)\n\n" +
		"[This page](note.md#public)\n\n[Alias of source](alias.txt)\n\n[Symlink](alias.png)\n\n" +
		"> [!mf-private] Review only\n> Internal example [private attachment](../private.txt)\n"
	for name, content := range map[string]string{
		"drafts/note.md": raw, "photo one.png": "image bytes", "attachment.txt": "attachment",
		"private.txt": "private attachment bytes", "unrelated.txt": "unrelated bytes",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0600))
	}
	source, err := build.NewFileBuild(root, "drafts/note.md", nil)
	require.NoError(t, err)
	require.NoError(t, os.Link(source.Source, filepath.Join(root, "drafts/alias.txt")))
	require.NoError(t, os.Symlink("../unrelated.txt", filepath.Join(root, "drafts/alias.png")))

	public, err := source.Preview(context.Background(), false)
	require.NoError(t, err)
	private, err := source.Preview(context.Background(), true)
	require.NoError(t, err)
	const host, prefix = "127.0.0.1:1234", "/session/"
	get := func(page *build.FilePreview, path string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		serveFileRequest(w, httptest.NewRequest(http.MethodGet, "http://"+host+prefix+path, nil), host, prefix, page)
		return w
	}
	require.Contains(t, get(public, "").Body.String(), "<h1>Public example</h1>")
	require.NotContains(t, public.HTML, "Internal example")
	require.Contains(t, public.HTML, `href="./#public"`)
	require.Contains(t, private.HTML, "Private Content review mode")
	require.Contains(t, private.HTML, "Internal example")

	resource := func(page *build.FilePreview, suffix string) string {
		t.Helper()
		match := regexp.MustCompile(`"(resources/[^"]+/` + regexp.QuoteMeta(suffix) + `)"`).FindStringSubmatch(page.HTML)
		require.Len(t, match, 2)
		return match[1]
	}
	image := resource(public, "photo%20one.png")
	require.Equal(t, "image bytes", get(public, image).Body.String())
	link := resource(public, "attachment.txt?mode=1#page")
	require.Equal(t, "attachment", get(public, link).Body.String())
	require.Equal(t, "attachment", get(public, link).Header().Get("Content-Disposition"))

	for _, path := range []string{"unrelated.txt", "drafts/note.md", "resources/", resource(public, "alias.txt"), resource(public, "alias.png"), resource(private, "private.txt")} {
		require.Equal(t, http.StatusNotFound, get(public, path).Code, path)
	}
	require.Equal(t, "private attachment bytes", get(private, resource(private, "private.txt")).Body.String())
	_, err = os.Stat(source.Output)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = source.Execute(context.Background())
	require.NoError(t, err)
	formal, err := os.ReadFile(source.Output)
	require.NoError(t, err)
	require.NotContains(t, string(formal), "Internal example")
	require.Contains(t, string(formal), "../photo%20one.png")
	input, err := os.ReadFile(source.Source)
	require.NoError(t, err)
	require.Equal(t, raw, string(input))
}
