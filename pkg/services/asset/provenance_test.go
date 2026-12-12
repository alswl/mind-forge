package asset

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAssetProvenanceFollowsTheIndexedRow(t *testing.T) {
	root, source := assetProject(t), t.TempDir()
	input := putAsset(t, source, "sample.png", "first image")
	service := fixedService()
	url, description := "https://example.invalid/source#original", "  Field sketch  "
	item, err := service.Add(root, source, input, AddOptions{Provenance: Provenance{SourceURL: &url, Description: &description}})
	require.NoError(t, err)
	require.Equal(t, "Field sketch", *item.Description)
	require.Equal(t, url, *item.SourceURL)

	index := filepath.Join(root, "mind-index.yaml")
	before, err := os.ReadFile(index)
	require.NoError(t, err)
	empty := ""
	clearURL := Provenance{SourceURL: &empty}
	preview, err := service.UpdateOneWithProvenance(root, root, item.Path, true, clearURL)
	require.NoError(t, err)
	require.True(t, preview.Changed)
	require.Equal(t, &url, preview.Provenance["source_url"].From)
	require.Nil(t, preview.Provenance["source_url"].To)
	after, err := os.ReadFile(index)
	require.NoError(t, err)
	require.Equal(t, before, after)

	_, err = service.UpdateOneWithProvenance(root, root, item.Path, false, clearURL)
	require.NoError(t, err)
	repeated, err := service.UpdateOneWithProvenance(root, root, item.Path, false, clearURL)
	require.NoError(t, err)
	require.False(t, repeated.Changed)
	require.Empty(t, repeated.Provenance)
	putAsset(t, root, item.Path, "new bytes at the same path")
	_, err = service.UpdateAll(root, false)
	require.NoError(t, err)
	_, err = service.Reconcile(root, false, true)
	require.NoError(t, err)
	require.NoError(t, service.Rename(root, item.Path, "assets/renamed.png", false))
	target := assetProject(t)
	_, err = service.Move(root, target, "assets/renamed.png", false)
	require.NoError(t, err)
	moved, err := Show(target, "assets/renamed.png")
	require.NoError(t, err)
	require.Nil(t, moved.SourceURL)
	require.Equal(t, "Field sketch", *moved.Description)

	replacement := putAsset(t, source, "renamed.png", "replacement image")
	replaced, err := service.Add(target, source, replacement, AddOptions{Force: true})
	require.NoError(t, err)
	require.Nil(t, replaced.SourceURL)
	require.Nil(t, replaced.Description)
	replaced, err = Show(target, "assets/renamed.png")
	require.NoError(t, err)
	require.Nil(t, replaced.Description)
}

func TestAssetProvenanceValidationDoesNotWrite(t *testing.T) {
	root, source := assetProject(t), t.TempDir()
	input := putAsset(t, source, "sample.png", "image")
	service := fixedService()
	for _, value := range []string{"relative", "https://", "https://user@host.invalid/image", "https://host.invalid/image\n", "file:///image"} {
		_, err := service.Add(root, source, input, AddOptions{Provenance: Provenance{SourceURL: &value}})
		require.ErrorContains(t, err, "--source-url")
	}
	for _, value := range []string{"   ", "first\nsecond", "first\tsecond"} {
		_, err := service.Add(root, source, input, AddOptions{Provenance: Provenance{Description: &value}})
		require.ErrorContains(t, err, "--description")
	}
	require.NoDirExists(t, filepath.Join(root, "assets"))
	raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	require.NoError(t, err)
	require.Equal(t, "schema: '1'\nterms: [] # retain exact bytes\n", string(raw))
}
