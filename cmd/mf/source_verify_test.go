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

func TestCollectionDescriptorConflictShowsLocalizedRecovery(t *testing.T) {
	batch := source.CollectionBatch{Results: []source.CollectionResult{{
		Entry: 1, Status: "valid", HTTPStatus: 200, Severity: "error",
		Reason: source.CollectionDescriptorChanged,
	}}}
	for _, test := range []struct{ locale, description, retry string }{
		{"en", "collection descriptor changed", "restore the registered original"},
		{"zh-CN", "集合描述文件已改动", "恢复已登记原文后重试"},
	} {
		t.Run(test.locale, func(t *testing.T) {
			var stdout bytes.Buffer
			require.NoError(t, renderCollectionBatch(&stdout, batch, i18n.New(test.locale)))
			require.Contains(t, stdout.String(), "HTTP 200")
			require.Contains(t, stdout.String(), "entries.md")
			require.Contains(t, stdout.String(), test.description)
			require.Contains(t, stdout.String(), test.retry)
		})
	}
}
