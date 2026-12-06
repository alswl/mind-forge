//go:build darwin || linux

package upgrade

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApplyPublishesBothCommandsThroughOneSelector(t *testing.T) {
	target, before := legacyFixture(t)
	bundle := newBundle(t)
	require.NoError(t, target.Apply(context.Background(), before, bundle, "v0.6.3", "v0.7.0"))
	after, err := target.Snapshot()
	require.NoError(t, err)
	matches, err := after.Matches(bundle)
	require.NoError(t, err)
	require.True(t, matches)
	for _, name := range []string{"mf", "mf-report"} {
		value, err := os.Readlink(filepath.Join(target.Dir, name))
		require.NoError(t, err)
		require.Equal(t, active+"/"+name, value)
	}
	require.NotEmpty(t, after.Generation)
	pending, err := target.NeedsRecovery()
	require.NoError(t, err)
	require.False(t, pending)
}

func TestApplyRespectsInstallerLockAndPreservesOldExecutable(t *testing.T) {
	target, before := legacyFixture(t)
	require.NoError(t, os.Mkdir(filepath.Join(target.Dir, lockName), 0700))
	err := target.Apply(context.Background(), before, newBundle(t), "v0.6.3", "v0.7.0")
	var stage *StageError
	require.ErrorAs(t, err, &stage)
	require.Equal(t, "upgrade_locked", stage.Kind)
	after, err := target.Snapshot()
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestInterruptedMigrationRestoresLegacyCommand(t *testing.T) {
	target, before := legacyFixture(t)
	ctx := context.Background()
	for _, dir := range []string{stateDir, stateDir + "/generations"} {
		require.NoError(t, target.root.Mkdir(dir, 0700))
	}
	bundle := newBundle(t)
	tx := transaction{Format: 1, Before: before, Old: randomID(), New: randomID()}
	require.NoError(t, target.prepare(ctx, tx.Old, "mf", "", true))
	require.NoError(t, target.prepare(ctx, tx.New, bundle.MF, bundle.Report, false))
	var err error
	tx.Next.MF, tx.Next.Primary, err = target.digest(generationPath(tx.New) + "/mf")
	require.NoError(t, err)
	tx.Next.Report, tx.Next.Companion, err = target.digest(generationPath(tx.New) + "/mf-report")
	require.NoError(t, err)
	raw, err := json.Marshal(tx)
	require.NoError(t, err)
	require.NoError(t, target.write(journalPath, raw))
	require.NoError(t, target.migrate(tx))
	require.NoError(t, target.Recover())
	after, err := target.Snapshot()
	require.NoError(t, err)
	require.Equal(t, before.MF, after.MF)
	require.Empty(t, after.Report)
	_, err = os.Lstat(filepath.Join(target.Dir, journalPath))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func legacyFixture(t *testing.T) (*Target, Snapshot) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mf")
	require.NoError(t, os.WriteFile(path, []byte("old official command"), 0700))
	target, err := Locate(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, target.Close()) })
	before, err := target.Snapshot()
	require.NoError(t, err)
	return target, before
}

func newBundle(t *testing.T) Bundle {
	t.Helper()
	dir := t.TempDir()
	bundle := Bundle{Directory: dir, MF: filepath.Join(dir, "mf"), Report: filepath.Join(dir, "mf-report")}
	require.NoError(t, os.WriteFile(bundle.MF, []byte("replacement primary"), 0700))
	require.NoError(t, os.WriteFile(bundle.Report, []byte("replacement report"), 0700))
	return bundle
}

func TestApplyReportsUnwritableInstallDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged user")
	}
	target, before := legacyFixture(t)
	bundle := newBundle(t)
	require.NoError(t, os.Chmod(target.Dir, 0500))
	defer func() { require.NoError(t, os.Chmod(target.Dir, 0700)) }()
	err := target.Apply(context.Background(), before, bundle, "v0.6.3", "v0.7.0")
	var stage *StageError
	require.ErrorAs(t, err, &stage)
	require.Equal(t, "upgrade_write_failed", stage.Kind)
	require.ErrorIs(t, err, os.ErrPermission)
	after, err := target.Snapshot()
	require.NoError(t, err)
	require.Equal(t, before, after)
}
