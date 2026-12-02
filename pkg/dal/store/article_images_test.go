package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type imageSyncFailure struct {
	OSFilesystem
	dir string
}

func (fs imageSyncFailure) SyncDir(dir string) error {
	if dir == fs.dir {
		return errInjected
	}
	return fs.OSFilesystem.SyncDir(dir)
}

func TestImageCommitRollsBackAfterPromotionOrJournalRename(t *testing.T) {
	for _, operation := range []string{"image", "journal"} {
		for _, existing := range []bool{false, true} {
			t.Run(operation+map[bool]string{true: "/retained", false: "/missing"}[existing], func(t *testing.T) {
				project := t.TempDir()
				target := filepath.Join(project, "cover.png")
				prior := ImageRecord{Version: 1, Target: "cover.png", Owner: "article:doc.md", Rule: "cover", Attempt: "pending"}
				dir := filepath.Join(project, ImageStateDirectory, ImageStateKey(prior.Target))
				require.NoError(t, os.MkdirAll(dir, 0700))
				stamp := time.Unix(123, 0)
				if existing {
					require.NoError(t, os.WriteFile(target, []byte("previous"), 0644))
					require.NoError(t, os.Chtimes(target, stamp, stamp))
					prior.Fingerprint, prior.Digest = strings.Repeat("1", 64), strings.Repeat("2", 64)
				}
				require.NoError(t, WriteImageRecord(dir, prior))
				success := prior
				success.Attempt, success.Fingerprint, success.Digest = "success", strings.Repeat("3", 64), strings.Repeat("4", 64)
				faultDir := project
				if operation == "journal" {
					faultDir = dir
				}
				writer := AtomicWriter{Filesystem: imageSyncFailure{dir: faultDir}}
				err := writer.CommitImage(dir, target, []byte("new"), prior, success)
				require.ErrorIs(t, err, errInjected)
				require.NotErrorIs(t, err, ErrImageRecovery)
				records, err := ReadImageRecords(project)
				require.NoError(t, err)
				prior.Attempt = "failed"
				require.Equal(t, []ImageRecord{prior}, records)
				if existing {
					require.FileExists(t, target)
					info, err := os.Stat(target)
					require.NoError(t, err)
					require.True(t, stamp.Equal(info.ModTime()))
					data, err := os.ReadFile(target)
					require.NoError(t, err)
					require.Equal(t, "previous", string(data))
				} else {
					require.NoFileExists(t, target)
				}
				require.NoError(t, (AtomicWriter{}).CommitImage(dir, target, []byte("new"), prior, success))
				records, err = ReadImageRecords(project)
				require.NoError(t, err)
				require.Equal(t, []ImageRecord{success}, records)
			})
		}
	}
}

type cancelImageRead struct {
	cancel context.CancelFunc
	calls  int
}

func (reader *cancelImageRead) Read(data []byte) (int, error) {
	reader.calls++
	reader.cancel()
	return copy(data, "chunk"), nil
}

func TestImageDigestStopsBetweenStreamReads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := &cancelImageRead{cancel: cancel}
	digest, err := digestImageReader(ctx, reader)
	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, digest)
	require.Equal(t, 1, reader.calls)
}
