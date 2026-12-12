package main

import (
	"bytes"

	"github.com/alswl/mind-forge/internal/i18n"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/services/source"
	"github.com/stretchr/testify/require"
)

func TestCollectionBatchShowsCleanupFailureAndSnapshotPath(t *testing.T) {
	var stdout bytes.Buffer
	batch := source.CollectionBatch{Results: []source.CollectionResult{{
		Entry: 1, Status: "saved", Severity: "error", Reason: "cleanup_failed",
		Snapshot: &model.SourceCollectionSnapshot{File: "snapshots/1-evidence.body"},
	}}}
	require.NoError(t, renderCollectionBatch(&stdout, batch, nil))
	require.Contains(t, stdout.String(), "cleanup_failed")
	require.Contains(t, stdout.String(), "snapshots/1-evidence.body")
	stdout.Reset()
	require.NoError(t, renderCollectionBatch(&stdout, batch, i18n.New("zh-CN")))
	require.Contains(t, stdout.String(), "条目")
	require.Contains(t, stdout.String(), "原因")
}
