package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileBuildKeepsSourceAndRebasesParsedLinks(t *testing.T) {
	root := t.TempDir()
	raw := "# Note\r\n\r\n[link][ref]\r\n\r\n" +
		"[ref]: <assets/file name.html?mode=1#part> \"link title\"\r\n\r\n" +
		"![image](<assets/image (1).png> \"image title\")\r\n\r\n" +
		"`[example](assets/test)`\r\n"
	putBuildFile(t, root, "input #%/notes.md", raw)
	adjacent, err := NewFileBuild(root, "input #%/notes.md", nil)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "input #%/notes.html"), adjacent.Output)
	_, err = adjacent.Execute(context.Background())
	require.NoError(t, err)
	local, err := os.ReadFile(adjacent.Output)
	require.NoError(t, err)
	require.Contains(t, string(local), `src="assets/image%20(1).png"`)

	output := "preview/nested/notes.html"
	file, err := NewFileBuild(root, "input #%/notes.md", &output)
	require.NoError(t, err)
	artifact, err := file.Execute(context.Background())
	require.NoError(t, err)
	html, err := os.ReadFile(file.Output)
	require.NoError(t, err)
	require.Len(t, html, artifact.Size)
	require.Contains(t, string(html), `href="../../input%20%23%25/assets/file%20name.html?mode=1#part"`)
	require.Contains(t, string(html), `src="../../input%20%23%25/assets/image%20(1).png"`)
	require.Contains(t, string(html), `<code>[example](assets/test)</code>`)
	source, err := os.ReadFile(file.Source)
	require.NoError(t, err)
	require.Equal(t, raw, string(source))
}

func TestFileBuildRejectsAliases(t *testing.T) {
	root := t.TempDir()
	const raw = "# Keep me\n"
	putBuildFile(t, root, "notes.md", raw)
	source := filepath.Join(root, "notes.md")
	require.NoError(t, os.Link(source, filepath.Join(root, "hard.html")))
	require.NoError(t, os.Symlink(source, filepath.Join(root, "soft.html")))
	require.NoError(t, os.Symlink(root, filepath.Join(root, "directory")))
	for _, alias := range []string{"hard.html", "soft.html", "directory/notes.md"} {
		t.Run(alias, func(t *testing.T) {
			file, err := NewFileBuild(root, "notes.md", &alias)
			require.NoError(t, err)
			_, err = file.Execute(context.Background())
			require.ErrorContains(t, err, "overlaps input")
			got, err := os.ReadFile(source)
			require.NoError(t, err)
			require.Equal(t, raw, string(got))
		})
	}
}

func TestFileBuildReadFailurePreservesPublishedOutput(t *testing.T) {
	root := t.TempDir()
	putBuildFile(t, root, "notes.md", "# Original\n")
	file, err := NewFileBuild(root, "notes.md", nil)
	require.NoError(t, err)
	_, err = file.Execute(context.Background())
	require.NoError(t, err)
	original, err := os.ReadFile(file.Output)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file.Source, []byte{0xff}, 0644))
	_, err = file.Execute(context.Background())
	require.ErrorContains(t, err, "valid UTF-8")
	got, err := os.ReadFile(file.Output)
	require.NoError(t, err)
	require.Equal(t, original, got)
}
