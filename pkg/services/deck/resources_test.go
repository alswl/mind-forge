package deck

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeckLocalImageConfinement(t *testing.T) {
	project := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(project, "assets"), 0o755))
	const safe = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><defs><path id="line" d="M0 0"/></defs><use href="#line"/></svg>`
	const active = `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://example.invalid/s.svg#id"/></svg>`
	require.NoError(t, os.WriteFile(filepath.Join(project, "assets", "plain svg.svg"), []byte(safe), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(project, "assets", "active.svg"), []byte(active), 0o600))
	require.NoError(t, os.Symlink("plain svg.svg", filepath.Join(project, "assets", "alias.svg")))
	root, err := os.OpenRoot(project)
	require.NoError(t, err)
	defer root.Close()
	inputs := []string{"assets"}
	source := "outputs/annual/slides.md"
	cache := make(map[string]string)
	image, err := localImage(root, inputs, source, "../../assets/plain%20svg.svg", cache)
	require.NoError(t, err)
	require.Equal(t, "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString([]byte(safe)), image)
	for _, test := range []struct{ ref, want string }{
		{"../../assets/active.svg", "expected local href"},
		{"../../assets/alias.svg", "symlinks are not supported"},
		{"../../../outside.svg", "outside the project input roots"},
		{"../../assets/plain%20svg.svg?external=1", "without a query or fragment"},
	} {
		_, err := localImage(root, inputs, source, test.ref, cache)
		require.ErrorContains(t, err, test.want)
	}
	require.ErrorContains(t, checkInputRoot(project, "build"), "overlaps")
	require.NoError(t, os.MkdirAll(filepath.Join(project, deckDirectory), 0o755))
	require.NoError(t, os.Symlink(deckDirectory, filepath.Join(project, "alias")))
	require.ErrorContains(t, checkInputRoot(project, "alias"), "overlaps")
}
