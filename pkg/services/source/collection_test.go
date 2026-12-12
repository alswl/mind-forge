package source

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/require"
)

func registerCollection(t *testing.T, service Service, project string) string {
	t.Helper()
	name := "evidence"
	input := putSource(t, t.TempDir(), "collection.md", "[Issue](https://example.test/page#L1) Reproduction.\n- [Review](https://example.test/denied#L2) Context.\n")
	result, err := service.Add(context.Background(), project, project, project, input, AddOptions{Collection: true, Name: &name})
	require.NoError(t, err)
	return *result.Source.Path
}

func TestCollectionSnapshotFailedRefreshPreservesCommittedBody(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	descriptor := registerCollection(t, service, project)
	ctx := context.Background()
	payload := "original"
	service.collectionTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		require.Empty(t, request.URL.Fragment)
		require.Empty(t, request.Header.Get("Authorization"))
		status := http.StatusOK
		if request.URL.Path == "/denied" {
			status = http.StatusForbidden
		}
		return &http.Response{StatusCode: status, ContentLength: -1, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})
	verified, err := service.RunCollection(ctx, project, "evidence", 0, false, false)
	require.NoError(t, err)
	require.Equal(t, "valid", verified.Results[0].Status)
	require.Equal(t, "permission_denied", verified.Results[1].Status)
	saved, err := service.RunCollection(ctx, project, "evidence", 1, true, false)
	require.NoError(t, err)
	require.Equal(t, "saved", saved.Results[0].Status)
	prior := joinPath(filepath.Dir(joinPath(project, descriptor)), saved.Results[0].Snapshot.File)

	payload = "replacement"
	service.WriteIndex = func(string, []byte) error { return errors.New("injected commit failure") }
	failed, err := service.RunCollection(ctx, project, "evidence", 1, true, false)
	require.NoError(t, err)
	require.True(t, failed.Failed())
	require.False(t, failed.Results[0].Changed)
	body, err := os.ReadFile(prior)
	require.NoError(t, err)
	require.Equal(t, "original", string(body))
	items, err := List(project, nil, nil)
	require.NoError(t, err)
	require.Equal(t, saved.Results[0].Snapshot, items[0].Collection.Entries[0].Snapshot)
	require.Equal(t, "valid", items[0].Collection.Entries[0].Verification.Status)
	files, err := os.ReadDir(filepath.Dir(prior))
	require.NoError(t, err)
	require.Len(t, files, 1)
}

func TestCollectionMoveRecoversAfterDestinationCommit(t *testing.T) {
	project, target := sourceProject(t), sourceProject(t)
	service := fixedService()
	putSource(t, target, "mind.yaml", "schema: '1'\nlayout:\n  sources: provenance\n")
	descriptor := registerCollection(t, service, project)
	service.WriteIndex = func(path string, raw []byte) error {
		if filepath.Dir(path) == project {
			return errors.New("injected source commit failure")
		}
		return (store.AtomicWriter{}).Write(path, raw, 0o644)
	}
	_, err := service.Move(project, target, "evidence", false)
	require.ErrorContains(t, err, "pending")
	service.WriteIndex = nil
	result, err := service.Move(project, target, "evidence", false)
	require.NoError(t, err)
	require.Equal(t, descriptor, result.OldPath)
	require.Equal(t, "provenance/.mf-collections/evidence/entries.md", result.NewPath)
	from, err := List(project, nil, nil)
	require.NoError(t, err)
	require.Empty(t, from)
	to, err := List(target, nil, nil)
	require.NoError(t, err)
	require.Len(t, to, 1)
	require.Equal(t, "https://example.test/page#L1", to[0].Collection.Entries[0].URL)
	require.NoError(t, store.ValidateCollection(target, "provenance", to[0]))
}
