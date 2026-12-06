//go:build darwin || linux

package upgrade

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunningImageIdentityMatchesTheExecutable(t *testing.T) {
	path, id, err := runningImage()
	require.NoError(t, err)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, identity(info), id)
}

func TestSnapshotRejectsAReplacedExecutingPath(t *testing.T) {
	target, before := legacyFixture(t)
	target.image = &before.Primary
	replacement := filepath.Join(target.Dir, "replacement")
	require.NoError(t, os.WriteFile(replacement, []byte("old official command"), 0700))
	require.NoError(t, os.Rename(replacement, filepath.Join(target.Dir, "mf")))
	_, err := target.Snapshot()
	require.ErrorContains(t, err, "no longer the executing image")
}
