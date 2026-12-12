package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/model"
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

func TestCollectionIndexRetainsMissingDescriptorAndLegacyReservedFile(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	descriptor := registerCollection(t, service, project)
	require.NoError(t, os.Remove(joinPath(project, descriptor)))
	putSource(t, project, "sources/file/evidence.md", "same-name ordinary file")
	putSource(t, project, "sources/.mf-collections/orphan/entries.md", "unregistered")
	legacy := "sources/.mf-collections/legacy.md"
	putSource(t, project, legacy, "registered evidence")
	doc, err := readIndex(project)
	require.NoError(t, err)
	items := sourceEntries(doc.Value)
	items = append(items, model.Source{Name: "legacy", Kind: "file", Path: &legacy})
	updated := doc.Value
	updated.Sources = &items
	_, err = service.save(project, doc, updated)
	require.NoError(t, err)
	for range 2 {
		index, err := service.Reconcile(project, false)
		require.NoError(t, err)
		require.Empty(t, index.Added)
		require.Len(t, index.Conflicts, 1)
		require.Equal(t, "sources/file/evidence.md", index.Conflicts[0].Path)
		require.Len(t, index.Removed, 1)
		require.Equal(t, descriptor, index.Removed[0].Path)
		require.EqualValues(t, 1, index.KeptCount)
	}
	clean, err := service.Clean(project, false)
	require.NoError(t, err)
	require.Empty(t, clean.Removed)
	found, err := List(project, nil, nil)
	require.NoError(t, err)
	require.Len(t, found, 2)
}

func TestCollectionSnapshotRetriesOwnedCleanupAndPreservesUnknownFiles(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	descriptor := registerCollection(t, service, project)
	bundle := filepath.Dir(joinPath(project, descriptor))
	body := "before"
	service.collectionTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	first, err := service.RunCollection(context.Background(), project, "evidence", 1, true, false)
	require.NoError(t, err)
	old := joinPath(bundle, first.Results[0].Snapshot.File)
	body = "after"
	service.removeSnapshotFile = func(path string) error {
		if path == old {
			return errors.New("injected previous snapshot cleanup failure")
		}
		return os.Remove(path)
	}
	refreshed, err := service.RunCollection(context.Background(), project, "evidence", 1, true, false)
	require.NoError(t, err)
	require.Equal(t, "cleanup_failed", refreshed.Results[0].Reason)
	require.FileExists(t, old)
	service.removeSnapshotFile = nil
	require.NoError(t, os.WriteFile(old, []byte("broken"), 0o600))
	_, err = service.RunCollection(context.Background(), project, "evidence", 1, true, false)
	require.ErrorContains(t, err, "digest does not match")
	require.FileExists(t, old)
	require.DirExists(t, filepath.Join(bundle, ".snapshot-transaction"))
	require.NoError(t, os.WriteFile(old, []byte("before"), 0o600))
	unknown := putSource(t, bundle, "snapshots/unrecognized.body", "external bytes")
	retried, err := service.RunCollection(context.Background(), project, "evidence", 1, true, false)
	require.NoError(t, err)
	require.Equal(t, "unchanged", retried.Results[0].Status)
	require.NoFileExists(t, old)
	require.FileExists(t, unknown)
	require.NoDirExists(t, filepath.Join(bundle, ".snapshot-transaction"))
}

func TestCollectionDuplicateNameCannotSelectWrongRegistration(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	descriptor := registerCollection(t, service, project)
	legacy := "sources/file/evidence.md"
	putSource(t, project, legacy, "legacy row")
	putSource(t, project, "sources/file/separate.md", "forces a sources-section rewrite")
	doc, err := readIndex(project)
	require.NoError(t, err)
	items := sourceEntries(doc.Value)
	items = append(items, model.Source{Name: "evidence", Kind: "file", Path: &legacy})
	updated := doc.Value
	updated.Sources = &items
	_, err = service.save(project, doc, updated)
	require.NoError(t, err)
	_, err = service.Reconcile(project, false)
	require.NoError(t, err)
	items, err = List(project, nil, nil)
	require.NoError(t, err)
	require.Len(t, items, 3)
	require.Equal(t, descriptor, *items[0].Path)
	require.Equal(t, legacy, *items[1].Path)
	_, err = service.Remove(project, legacy, false, true, false)
	require.ErrorContains(t, err, "multiple registrations")
	require.FileExists(t, joinPath(project, descriptor))
	require.FileExists(t, joinPath(project, legacy))
}

func TestCollectionNetworkRejectsDescriptorEditBeforeCommit(t *testing.T) {
	for _, snapshot := range []bool{false, true} {
		t.Run(fmt.Sprint(snapshot), func(t *testing.T) {
			project := sourceProject(t)
			service := fixedService()
			descriptor := registerCollection(t, service, project)
			index := filepath.Join(project, "mind-index.yaml")
			before, err := os.ReadFile(index)
			require.NoError(t, err)
			service.collectionTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				require.NoError(t, os.WriteFile(joinPath(project, descriptor), []byte("edited"), 0o600))
				return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader("body"))}, nil
			})
			batch, err := service.RunCollection(context.Background(), project, "evidence", 1, snapshot, false)
			require.NoError(t, err)
			require.True(t, batch.Failed())
			require.False(t, batch.Results[0].Changed)
			require.Equal(t, "descriptor_changed", batch.Results[0].Reason)
			require.Contains(t, batch.Results[0].Hint, "entries.md")
			require.Equal(t, 200, batch.Results[0].HTTPStatus)
			after, err := os.ReadFile(index)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

func TestCollectionProbeClassifiesLocalWriteFailure(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader("body"))}, nil
	})}
	result := CollectionResult{URL: "https://example.test/"}
	probeCollection(context.Background(), client, &result, failedCollectionWriter{}, 20)
	require.Equal(t, "snapshot_staging_failed", result.Reason)
}

type failedCollectionWriter struct{}

func (failedCollectionWriter) Write([]byte) (int, error) { return 0, errors.New("local write failed") }

func TestCollectionLocalRecoveryAtBothCommitBoundaries(t *testing.T) {
	for _, operation := range []string{"register", "rename", "update", "remove"} {
		for _, phase := range []string{"bundle-moved", "index-committed"} {
			t.Run(operation+"/"+phase, func(t *testing.T) {
				project := sourceProject(t)
				service := fixedService()
				name := "evidence"
				input := putSource(t, t.TempDir(), "collection.md", "[Item](https://example.test/#L1) Evidence.\n")
				options := AddOptions{Name: &name, Collection: true}
				ctx := context.Background()
				if operation != "register" {
					registerCollection(t, service, project)
				}
				target := joinPath(project, "sources/.mf-collections/renamed/entries.md")
				newName := "renamed"
				run := func() error {
					switch operation {
					case "register":
						_, err := service.Add(ctx, project, project, project, input, options)
						return err
					case "rename":
						_, err := service.RenameContext(ctx, project, project, name, target, false, false)
						return err
					case "update":
						_, err := service.UpdateContext(ctx, project, name, &newName, nil)
						return err
					default:
						_, err := service.RemoveContext(ctx, project, name, false, false, false)
						return err
					}
				}
				service.collectionCheckpoint = func(got string) error {
					if got == phase {
						return errors.New("interrupted at checkpoint")
					}
					return nil
				}
				require.ErrorContains(t, run(), "interrupted at checkpoint")
				require.FileExists(t, joinPath(project, "sources/.mf-collections/.local-evidence.json"))
				service.collectionCheckpoint = nil
				require.NoError(t, run())
				require.NoFileExists(t, joinPath(project, "sources/.mf-collections/.local-evidence.json"))
				items, err := List(project, nil, nil)
				require.NoError(t, err)
				if operation == "remove" {
					require.Empty(t, items)
					require.NoDirExists(t, joinPath(project, "sources/.mf-collections/evidence"))
				} else {
					require.Len(t, items, 1)
					require.FileExists(t, joinPath(project, *items[0].Path))
					if operation != "register" {
						require.Equal(t, newName, items[0].Name)
					}
				}
			})
		}
	}
}

func TestCollectionLocalCancellationRollsBackBeforeIndex(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	old := registerCollection(t, service, project)
	index := filepath.Join(project, "mind-index.yaml")
	before, err := os.ReadFile(index)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service.collectionCheckpoint = func(string) error { cancel(); return nil }
	_, err = service.RenameContext(ctx, project, project, "evidence", joinPath(project, "sources/.mf-collections/renamed/entries.md"), false, false)
	require.ErrorIs(t, err, context.Canceled)
	after, err := os.ReadFile(index)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.FileExists(t, joinPath(project, old))
	_, err = service.RemoveContext(ctx, project, "evidence", false, true, false)
	require.ErrorIs(t, err, context.Canceled)
	require.FileExists(t, joinPath(project, old))
}

func TestCollectionStagingFailureSkipsRemainingRequests(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	registerCollection(t, service, project)
	requests := 0
	service.collectionTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(strings.NewReader("response"))}, nil
	})
	service.wrapSnapshotStage = func(io.Writer) io.Writer { return failedCollectionWriter{} }
	batch, err := service.RunCollection(context.Background(), project, "evidence", 0, true, false)
	require.NoError(t, err)
	require.Equal(t, 1, requests)
	require.Len(t, batch.Results, 2)
	require.Equal(t, "failed", batch.Results[0].Status)
	require.Equal(t, "snapshot_staging_failed", batch.Results[0].Reason)
	require.Equal(t, "skipped", batch.Results[1].Status)
}

func TestCollectionRecoveryRefusesFilesChangedAfterRemovalWasStaged(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	registerCollection(t, service, project)
	service.collectionCheckpoint = func(string) error { return errors.New("interrupted") }
	_, err := service.RemoveContext(context.Background(), project, "evidence", false, false, false)
	require.ErrorContains(t, err, "interrupted")
	stage := joinPath(project, "sources/.mf-collections/.local-evidence.stage")
	unknown := putSource(t, stage, "unknown.md", "external bytes")
	service.collectionCheckpoint = nil
	_, err = service.RemoveContext(context.Background(), project, "evidence", false, false, false)
	require.ErrorContains(t, err, "bundle has changed")
	require.FileExists(t, unknown)
	require.FileExists(t, filepath.Join(stage, "entries.md"))
}
