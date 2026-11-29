package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCRLFPrivateCalloutPreservesRevisionAndParagraphBytes(t *testing.T) {
	root := t.TempDir()
	const id = "::idea::post"
	source := filepath.Join(root, "outputs/idea/post.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(source), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "mind.yaml"), []byte("schema: '1'\ncontent_layout: category\n"), 0644))
	const plain = "# Post\r\n\r\nA\r\n\r\nB\r\n"
	render := func(sourceBytes string) (string, string) {
		t.Helper()
		require.NoError(t, os.WriteFile(source, []byte(sourceBytes), 0644))
		p, err := Prepare(root, root, id, Options{Context: t.Context()})
		require.NoError(t, err)
		body, revision, _, err := p.RenderWithRevision()
		require.NoError(t, err)
		check, err := p.Revision()
		require.NoError(t, err)
		require.Equal(t, revision, check)
		actual, err := os.ReadFile(source)
		require.NoError(t, err)
		require.Equal(t, sourceBytes, string(actual))
		return body, revision
	}
	body, revision := render(plain)
	for _, annotated := range []string{
		"# Post\r\n\r\nA\r\n\r\n> [!mf-private] Notes\r\n> Something private.\r\n\r\nB\r\n",
		"# Post\r\n\r\nA\r\n> [!mf-private] Notes\r\n> Something private.\r\n\r\nB\r\n",
	} {
		result, id := render(annotated)
		require.Equal(t, revision, id)
		require.Equal(t, body, result)
		require.Contains(t, result, "A\n\nB")
	}
}
