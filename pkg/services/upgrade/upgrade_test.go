//go:build darwin || linux

package upgrade

import (
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/services/versioncheck"
	"github.com/stretchr/testify/require"
)

func TestAssetMatchesOfficialIdentityAndRejectsAmbiguity(t *testing.T) {
	const name = "mf-v0.8.0-x86_64-unknown-linux-gnu.tar.gz"
	const canonical = "https://github.com/alswl/mind-forge/releases/download/v0.8.0/" + name
	entry := versioncheck.Asset{ID: 2, Name: name, Size: 100, Digest: "sha256:" + strings.Repeat("1", 64), State: "uploaded", URL: canonical}
	release := versioncheck.Release{ID: 1, Tag: "v0.8.0", Assets: []versioncheck.Asset{entry}}
	got, err := asset(release, name, 1024)
	require.NoError(t, err)
	require.Equal(t, canonical, got.URL)
	release.Assets = append(release.Assets, entry)
	_, err = asset(release, name, 1024)
	require.Error(t, err)
	release.Assets = release.Assets[:1]
	release.Assets[0].URL = "https://example.com/" + name
	_, err = asset(release, name, 1024)
	require.Error(t, err)
}
