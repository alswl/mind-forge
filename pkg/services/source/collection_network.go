package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
)

const collectionMaxBody = 64 << 20

const CollectionDescriptorChanged = "descriptor_changed"

const collectionDescriptorHint = "Check entries.md. Preserve any external edits separately, restore the registered original, and retry."

type CollectionResult struct {
	Entry      int                             `json:"entry"`
	Kind       string                          `json:"kind"`
	Label      string                          `json:"label"`
	URL        string                          `json:"url"`
	Status     string                          `json:"status"`
	Severity   string                          `json:"severity"`
	Changed    bool                            `json:"changed"`
	HTTPStatus int                             `json:"http_status,omitempty"`
	Hint       string                          `json:"hint,omitempty"`
	Reason     string                          `json:"reason,omitempty"`
	Snapshot   *model.SourceCollectionSnapshot `json:"snapshot,omitempty"`
}

type CollectionBatch struct {
	Kind      string             `json:"kind"`
	Identity  string             `json:"identity"`
	Path      string             `json:"path"`
	Operation string             `json:"operation"`
	DryRun    bool               `json:"dry_run"`
	Results   []CollectionResult `json:"results"`
}

func markCollectionDescriptorChanged(result *CollectionResult) {
	result.Reason = CollectionDescriptorChanged
	result.Hint = collectionDescriptorHint
	result.Severity = "error"
	result.Changed = false
}

func (batch CollectionBatch) Failed() bool {
	for _, entry := range batch.Results {
		if entry.Severity != "info" {
			return true
		}
	}
	return false
}

func (service Service) RunCollection(ctx context.Context, project, selector string, ordinal int, snapshot, dryRun bool) (CollectionBatch, error) {
	var batch CollectionBatch
	doc, err := readIndex(project)
	if err != nil {
		return batch, err
	}
	layout, err := projectLayout(project)
	if err != nil {
		return batch, err
	}
	items := sourceEntries(doc.Value)
	name, err := ResolveSelector(items, selector)
	if err != nil {
		return batch, err
	}
	pos := 0
	for items[pos].Name != name {
		pos++
	}
	item := items[pos]
	if item.Collection == nil {
		err := output.Usage("select a Source collection and a valid entry ordinal", "")
		err.Display = &output.DiagnosticText{MessageKey: "collection.select"}
		return batch, err
	}
	if ordinal < 0 || ordinal > len(item.Collection.Entries) {
		maximum := fmt.Sprint(len(item.Collection.Entries))
		err := output.Usage("--entry must be between 1 and "+maximum+" for this collection", "")
		err.Display = &output.DiagnosticText{MessageKey: "collection.range", Values: []string{"--entry", maximum}}
		return batch, err
	}
	if err := store.ValidateCollection(project, layout.Sources, item); err != nil {
		return batch, err
	}
	batch = CollectionBatch{Kind: "source", Identity: name, Path: *item.Path, Operation: "verify", DryRun: dryRun}
	if snapshot {
		batch.Operation = "snapshot"
	}
	for i, entry := range item.Collection.Entries {
		if ordinal == 0 || ordinal == i+1 {
			batch.Results = append(batch.Results, CollectionResult{Entry: i + 1, Kind: entry.Kind, Label: entry.Label, URL: entry.URL, Status: "planned", Severity: "info"})
		}
	}
	if dryRun {
		return batch, nil
	}
	if snapshot {
		if err := lifecycle.RecoverSnapshot(project, item, service.removeSnapshotFile); err != nil {
			return batch, fmt.Errorf("recover prior snapshot: %w", err)
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy, transport.DisableCompression, transport.MaxResponseHeaderBytes = nil, true, 64<<10
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: collectionRedirect}
	if service.collectionTransport != nil {
		client.Transport = service.collectionTransport
	}
	bounded, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	updated := doc.Value
	updated.Sources = &items
	collection := *item.Collection
	collection.Entries = append([]model.SourceCollectionEntry(nil), collection.Entries...)
	items[pos].Collection = &collection
	remaining := int64(256 << 20)
	stop := ""
	for i := range batch.Results {
		result := &batch.Results[i]
		entry := &collection.Entries[result.Entry-1]
		if bounded.Err() != nil || stop != "" {
			if stop == "" {
				stop = "interrupted"
			}
			result.Status, result.Severity, result.Reason = "skipped", "error", stop
			continue
		}
		if snapshot && entry.Snapshot != nil {
			if err := store.ValidateCollectionSnapshot(project, *item.Path, result.Entry, *entry.Snapshot); err != nil {
				result.Status, result.Severity, result.Reason = "failed", "error", "invalid_snapshot"
				continue
			}
		}
		var next model.SourceCollectionSnapshot
		var staged string
		var journal lifecycle.SnapshotJournal
		if snapshot {
			file, intent, err := lifecycle.StartSnapshot(project, items[pos], result.Entry)
			journal = intent
			if err != nil {
				result.Status, result.Severity, result.Reason = "failed", "error", "snapshot_staging_failed"
				stop = result.Reason
				continue
			}
			staged = file.Name()
			digest := sha256.New()
			destination := io.MultiWriter(file, digest)
			if service.wrapSnapshotStage != nil {
				destination = service.wrapSnapshotStage(destination)
			}
			next.Size = probeCollection(bounded, client, result, destination, min(collectionMaxBody, remaining))
			remaining -= min(next.Size, remaining)
			next.SHA256 = hex.EncodeToString(digest.Sum(nil))
			var syncErr error
			if result.Status == "valid" {
				syncErr = file.Sync()
			}
			if err := errors.Join(syncErr, file.Close()); err != nil {
				result.Status, result.Severity, result.Reason = "failed", "error", "snapshot_staging_failed"
				stop = result.Reason
			}
		} else {
			probeCollection(bounded, client, result, nil, 0)
		}
		if !snapshot {
			next := model.SourceCollectionVerification{Status: result.Status, HTTPStatus: result.HTTPStatus, Reason: result.Reason}
			result.Changed = entry.Verification != next
			entry.Verification = next
			continue
		}
		if result.Status != "valid" {
			if result.Reason == "snapshot_staging_failed" {
				stop = result.Reason
			}
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		if bounded.Err() != nil {
			result.Status, result.Severity, result.Reason = "skipped", "error", "interrupted"
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		if err := store.ValidateCollection(project, layout.Sources, item); err != nil {
			result.Status = "failed"
			markCollectionDescriptorChanged(result)
			stop = result.Reason
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		if entry.Snapshot != nil {
			if err := store.ValidateCollectionSnapshot(project, *item.Path, result.Entry, *entry.Snapshot); err != nil {
				result.Status, result.Severity, result.Reason = "failed", "error", "invalid_snapshot"
				stop = result.Reason
				service.finishSnapshot(project, items[pos], result)
				continue
			}
		}
		next.File = fmt.Sprintf("snapshots/%d-%s.body", result.Entry, next.SHA256)
		result.Snapshot = &next
		if entry.Snapshot != nil && *entry.Snapshot == next {
			result.Status = "unchanged"
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		journal.Next = &next
		if err := lifecycle.WriteSnapshotJournal(filepath.Dir(staged), journal); err != nil {
			result.Status, result.Severity, result.Reason = "failed", "error", "snapshot_journal_failed"
			stop = result.Reason
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		prior := entry.Snapshot
		entry.Snapshot = &next
		items[pos].UpdatedAt = service.timestamp()
		published := false
		descriptorChanged := false
		relative := filepath.ToSlash(filepath.Join(filepath.Dir(*item.Path), next.File))
		path, err := store.CollectionPath(project, relative)
		if err == nil {
			err = store.EnsureCollectionParent(path)
		}
		if err == nil {
			err = store.PublishStagedFile(staged, path, func() (bool, error) {
				if err := bounded.Err(); err != nil {
					return false, err
				}
				if err := store.ValidateCollection(project, layout.Sources, item); err != nil {
					descriptorChanged = true
					return false, err
				}
				if prior != nil {
					if err := store.ValidateCollectionSnapshot(project, *item.Path, result.Entry, *prior); err != nil {
						return false, err
					}
				}
				var saveErr error
				published, saveErr = service.saveCollection(project, doc, updated)
				return published, saveErr
			})
		}
		if err != nil {
			result.Status, result.Severity, result.Reason = "failed", "error", "publication_failed"
			if descriptorChanged {
				markCollectionDescriptorChanged(result)
			}
			stop = result.Reason
			if !published {
				entry.Snapshot, result.Snapshot = prior, nil
			}
			result.Changed = published
			service.finishSnapshot(project, items[pos], result)
			continue
		}
		result.Status, result.Changed = "saved", true
		service.finishSnapshot(project, items[pos], result)
		if result.Reason == "cleanup_failed" {
			stop = result.Reason
		}

		doc, err = readIndex(project)
		if err != nil {
			stop = "index_reload_failed"
			continue
		}
		// Use only the exact revision just committed. A newer writer must not
		// have its changes silently overwritten by the next entry.
		if !sameCollectionRevision(doc, updated) {
			stop = "index_conflict"
		} else {
			updated = doc.Value
			updated.Sources = &items
		}
	}
	if !snapshot {
		if ctx.Err() == nil && store.ValidateCollection(project, layout.Sources, item) != nil {
			for i := range batch.Results {
				result := &batch.Results[i]
				if result.Status != "skipped" {
					markCollectionDescriptorChanged(result)
				}
			}
			return batch, nil
		}
		changed := false
		for _, result := range batch.Results {
			changed = changed || result.Changed
		}
		if changed {
			items[pos].UpdatedAt = service.timestamp()
			published := false
			err := ctx.Err()
			if err == nil {
				published, err = service.saveCollection(project, doc, updated)
			}
			if !published || err != nil {
				for i := range batch.Results {
					result := &batch.Results[i]
					if result.Changed {
						result.Changed = published
						result.Severity = "error"
						result.Reason = "verification_commit_failed"
					}
				}
			}
		}
	}
	return batch, nil
}

func sameCollectionRevision(doc *store.IndexDocument, updated model.Index) bool {
	// The index may retain other sections and their YAML formatting.
	// Compare the decoded records before accepting the new commit base.
	expected, err := json.Marshal(updated.Sources)
	actual, actualErr := json.Marshal(doc.Value.Sources)
	return err == nil && actualErr == nil && bytes.Equal(expected, actual)
}

var collectionRedirectDenied = errors.New("collection redirect not permitted")

func collectionRedirect(request *http.Request, via []*http.Request) error {
	origin := via[0].URL
	if len(via) > 5 || origin.Scheme != request.URL.Scheme || !strings.EqualFold(origin.Host, request.URL.Host) || request.URL.User != nil {
		return collectionRedirectDenied
	}
	request.Header.Del("Referer")
	return nil
}

func probeCollection(ctx context.Context, client *http.Client, result *CollectionResult, destination io.Writer, limit int64) int64 {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	target, err := url.Parse(result.URL)
	if err != nil {
		result.Status, result.Severity, result.Reason = "failed", "error", "network_policy"
		return 0
	}
	target.Fragment, target.RawFragment = "", ""
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		result.Status, result.Severity, result.Reason = "failed", "error", "network_policy"
		return 0
	}
	request.Header.Set("User-Agent", "")
	response, err := client.Do(request)
	if err != nil {
		reason := "transport"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "timeout"
		} else if errors.Is(err, collectionRedirectDenied) {
			reason = "redirect_policy"
		}
		result.Status, result.Severity, result.Reason = "failed", "error", reason
		return 0
	}
	defer response.Body.Close()
	result.HTTPStatus = response.StatusCode
	switch {
	case response.StatusCode == 401 || response.StatusCode == 403:
		result.Status, result.Severity = "permission_denied", "warning"
	case response.StatusCode < 200 || response.StatusCode >= 300:
		result.Status, result.Severity, result.Reason = "failed", "error", "http_status"
	default:
		result.Status = "valid"
		if destination != nil {
			if response.ContentLength > limit {
				result.Status, result.Severity, result.Reason = "failed", "error", "size_limit"
				return 0
			}
			n, err := io.Copy(collectionStageWriter{destination}, io.LimitReader(response.Body, limit+1))
			if err != nil {
				reason := "transport"
				if errors.Is(err, errCollectionStageWrite) {
					reason = "snapshot_staging_failed"
				} else if errors.Is(err, context.DeadlineExceeded) {
					reason = "timeout"
				}
				result.Status, result.Severity, result.Reason = "failed", "error", reason
			} else if n > limit {
				result.Status, result.Severity, result.Reason = "failed", "error", "size_limit"
			}
			return n
		}
	}
	return 0
}

func (service Service) finishSnapshot(project string, item model.Source, result *CollectionResult) {
	// Read a fresh decision record so a failed or conflicting commit cannot
	// retire files owned by a newer index.
	doc, err := readIndex(project)
	if err == nil {
		err = errors.New("collection changed during snapshot publication")
		for _, current := range sourceEntries(doc.Value) {
			if current.Name == item.Name && current.Collection != nil && current.Path != nil && *current.Path == *item.Path {
				err = lifecycle.RecoverSnapshot(project, current, service.removeSnapshotFile)
				break
			}
		}
	}
	if err != nil {
		result.Severity = "error"
		if result.Reason == "" {
			result.Reason = "cleanup_failed"
		}
	}
}

var errCollectionStageWrite = errors.New("collection snapshot stage write failed")

type collectionStageWriter struct{ io.Writer }

func (w collectionStageWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err != nil {
		return n, errors.Join(errCollectionStageWrite, err)
	}
	if n != len(p) {
		return n, errors.Join(errCollectionStageWrite, io.ErrShortWrite)
	}
	return n, nil
}
