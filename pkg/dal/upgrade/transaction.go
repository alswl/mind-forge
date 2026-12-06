//go:build darwin || linux

package upgrade

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/alswl/mind-forge/pkg/dal/store"
)

const journalPath = stateDir + "/transaction.json"

type StageError struct {
	Kind  string
	Cause error
}

func (err *StageError) Error() string { return err.Cause.Error() }
func (err *StageError) Unwrap() error { return err.Cause }

func lockFailure(err error) error {
	if errors.Is(err, os.ErrExist) || errors.Is(err, syscall.EWOULDBLOCK) {
		return &StageError{"upgrade_locked", err}
	}
	return &StageError{"upgrade_write_failed", err}
}

type generationManifest struct {
	Tag    string `json:"tag"`
	MF     string `json:"mf_sha256"`
	Report string `json:"mf_report_sha256,omitempty"`
}

type transaction struct {
	Format int
	Before Snapshot
	Old    string
	New    string
	Next   Snapshot
}

func (t *Target) NeedsRecovery() (bool, error) {
	if _, err := t.root.Lstat(lockName); err == nil || !errors.Is(err, os.ErrNotExist) {
		return err == nil, err
	}
	if err := t.privateDir(stateDir); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	_, err := t.root.Lstat(journalPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

type lockOwner struct {
	PID       int
	Directory fileIdentity
}

func (t *Target) acquire() (func() error, error) {
	guard, err := store.AcquireWriteLock(t.Dir)
	if err != nil {
		return nil, err
	}
	defer guard.Close()
	if err := t.checkDirectory(); err != nil {
		return nil, err
	}
	err = t.root.Mkdir(lockName, 0700)
	if errors.Is(err, os.ErrExist) {
		if t.staleLock() {
			if err = t.root.Remove(lockName + "/owner.json"); err == nil {
				err = t.root.Remove(lockName)
			}
			if err == nil {
				err = t.root.Mkdir(lockName, 0700)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	info, err := t.root.Lstat(lockName)
	if err != nil {
		return nil, err
	}
	release := func() error {
		now, err := t.root.Lstat(lockName)
		if err != nil || !os.SameFile(info, now) {
			return fmt.Errorf("installation lock disappeared or changed")
		}
		if err := t.root.Remove(lockName + "/owner.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return t.root.Remove(lockName)
	}
	raw, _ := json.Marshal(lockOwner{os.Getpid(), identity(info)})
	if err := t.write(lockName+"/owner.json", raw); err != nil {
		return nil, errors.Join(err, release())
	}
	return release, nil
}

func (t *Target) staleLock() bool {
	if t.privateDir(lockName) != nil {
		return false
	}
	info, err := t.root.Lstat(lockName)
	if err != nil {
		return false
	}
	var owner lockOwner
	if t.read(lockName+"/owner.json", &owner) != nil || owner.PID <= 1 || owner.Directory != identity(info) {
		return false
	}
	return errors.Is(syscall.Kill(owner.PID, 0), syscall.ESRCH)
}

func (t *Target) Apply(ctx context.Context, before Snapshot, bundle Bundle, oldTag, newTag string) (err error) {
	release, err := t.acquire()
	if err != nil {
		return lockFailure(err)
	}
	defer func() {
		if e := release(); e != nil {
			err = errors.Join(err, &StageError{"upgrade_recovery_required", e})
		}
	}()
	state, err := t.Snapshot()
	if err != nil || before != state {
		return &StageError{"upgrade_manual_required", fmt.Errorf("installation changed before writing")}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := t.sync("."); err != nil {
		return err
	}
	if _, err := t.root.Lstat(journalPath); !errors.Is(err, os.ErrNotExist) {
		return &StageError{"upgrade_recovery_required", fmt.Errorf("an installation transaction already exists")}
	}
	for _, dir := range []string{stateDir, stateDir + "/generations"} {
		if err := t.root.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := t.privateDir(dir); err != nil {
			return err
		}
	}
	tx := transaction{Format: 1, Before: before, Old: before.Generation, New: randomID()}
	if tx.Old == "" {
		tx.Old = randomID()
		if err := t.prepare(ctx, tx.Old, "mf", presentPath(before.Report, "mf-report"), true); err != nil {
			return err
		}
		if err := t.recordGeneration(tx.Old, oldTag, before); err != nil {
			return err
		}
	}
	if err := t.prepare(ctx, tx.New, bundle.MF, bundle.Report, false); err != nil {
		return err
	}
	tx.Next.MF, tx.Next.Primary, err = t.digest(generationPath(tx.New) + "/mf")
	if err != nil {
		return err
	}
	if bundle.Report != "" {
		tx.Next.Report, tx.Next.Companion, err = t.digest(generationPath(tx.New) + "/mf-report")
		if err != nil {
			return err
		}
	}
	if err := t.recordGeneration(tx.New, newTag, tx.Next); err != nil {
		return err
	}
	raw, err := json.Marshal(tx)
	if err != nil {
		return err
	}
	if err := t.validateTransaction(tx); err != nil {
		return err
	}
	if err := t.write(journalPath, raw); err != nil {
		return err
	}
	if err := t.sync(stateDir); err != nil {
		return err
	}
	if err := t.checkDirectory(); err != nil {
		return t.recoverFailure(err, tx)
	}
	if err := t.migrate(tx); err != nil {
		return t.recoverFailure(err, tx)
	}
	if err := ctx.Err(); err != nil {
		return t.recoverFailure(err, tx)
	}
	if err := t.checkDirectory(); err != nil {
		return t.recoverFailure(err, tx)
	}
	if err := t.switchTo(tx.New); err != nil {
		return t.recoverFailure(err, tx)
	}
	if err := t.sync(stateDir); err != nil {
		return &StageError{"upgrade_commit_uncertain", fmt.Errorf("new generation is visible, but could not sync its selector: %w", err)}
	}
	if err := t.finish(tx, true); err != nil {
		return &StageError{"upgrade_recovery_required", fmt.Errorf("new generation is active: %w", err)}
	}
	return nil
}

func presentPath(hash, path string) string {
	if hash == "" {
		return ""
	}
	return path
}

func randomID() string { var raw [16]byte; _, _ = rand.Read(raw[:]); return hex.EncodeToString(raw[:]) }

func (t *Target) prepare(ctx context.Context, id, mf, report string, local bool) error {
	dir := generationPath(id)
	if err := t.root.Mkdir(dir, 0700); err != nil {
		return err
	}
	for _, part := range []struct{ path, name string }{{mf, "mf"}, {report, "mf-report"}} {
		if part.path == "" {
			continue
		}
		var file *os.File
		var err error
		if local {
			file, err = t.root.Open(part.path)
		} else {
			file, err = os.Open(part.path)
		}
		if err != nil {
			return err
		}
		mode := os.FileMode(0755)
		if local {
			info, statErr := file.Stat()
			if statErr != nil {
				return errors.Join(statErr, file.Close())
			}
			mode = info.Mode().Perm()
		}
		err = t.copy(ctx, file, dir+"/"+part.name, mode)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return errors.Join(t.sync(dir), t.sync(stateDir+"/generations"))
}

func (t *Target) copy(ctx context.Context, source *os.File, name string, mode os.FileMode) error {
	file, err := t.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, &contextReader{ctx, source})
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func (t *Target) write(path string, raw []byte) error {
	tmp := filepath.Dir(path) + "/.record-" + randomID()
	file, err := t.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, t.root.Remove(tmp))
	}
	if err := t.root.Rename(tmp, path); err != nil {
		return errors.Join(err, t.root.Remove(tmp))
	}
	return nil
}

func (t *Target) read(path string, result any) error {
	info, err := t.root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !safeInfo(info, identity(t.dirInfo)) || info.Size() > 64<<10 {
		return fmt.Errorf("unsafe state record: %s", path)
	}
	file, err := t.root.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 64<<10+1))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, result)
}

func (t *Target) sync(path string) error {
	file, err := t.root.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

func (t *Target) setLink(name, value string) error {
	tmp := filepath.Dir(name) + "/.link-" + randomID()
	if err := t.root.Symlink(value, tmp); err != nil {
		return err
	}
	if err := t.root.Rename(tmp, name); err != nil {
		return errors.Join(err, t.root.Remove(tmp))
	}
	return nil
}

func (t *Target) switchTo(id string) error {
	return t.setLink(active, "generations/"+id)
}

func (t *Target) migrate(tx transaction) error {
	if tx.Before.Generation == "" {
		if err := t.switchTo(tx.Old); err != nil {
			return err
		}
		if err := t.sync(stateDir); err != nil {
			return err
		}
		if err := t.setLink("mf", active+"/mf"); err != nil {
			return err
		}
	}
	if tx.Before.Report == "" && tx.Next.Report == "" {
		return t.sync(".")
	}
	if tx.Before.Generation == "" || tx.Before.Report == "" {
		if err := t.setLink("mf-report", active+"/mf-report"); err != nil {
			return err
		}
	}
	return t.sync(".")
}

func (t *Target) recordGeneration(id, tag string, snapshot Snapshot) error {
	dir := generationPath(id)
	raw, err := json.Marshal(generationManifest{Tag: tag, MF: snapshot.MF, Report: snapshot.Report})
	if err != nil {
		return err
	}
	if err := t.write(dir+"/manifest.json", raw); err != nil {
		return err
	}
	return t.sync(dir)
}
