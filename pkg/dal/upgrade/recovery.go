//go:build darwin || linux

package upgrade

import (
	"context"
	"errors"
	"fmt"
	"os"
)

func (t *Target) Recover() (err error) {
	release, err := t.acquire()
	if err != nil {
		return &StageError{"upgrade_locked", err}
	}
	defer func() { err = errors.Join(err, release()) }()
	var tx transaction
	err = t.read(journalPath, &tx)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := t.validateTransaction(tx); err != nil {
		return err
	}
	current, err := t.current()
	if err != nil {
		return err
	}
	return t.finish(tx, current == tx.New)
}

func (t *Target) validateTransaction(tx transaction) error {
	if tx.Format != 1 || !validID(tx.New) || !validID(tx.Old) || tx.New == tx.Old || (tx.Before.Generation != "" && tx.Before.Generation != tx.Old) {
		return fmt.Errorf("invalid upgrade transaction")
	}
	current, err := t.current()
	if err != nil {
		return err
	}
	if current != tx.Old && current != tx.New && !(current == "" && tx.Before.Generation == "") {
		return fmt.Errorf("selector disagrees with transaction")
	}
	for _, check := range []struct {
		id       string
		snapshot Snapshot
	}{{tx.Old, tx.Before}, {tx.New, tx.Next}} {
		if err := t.privateDir(generationPath(check.id)); err != nil {
			return err
		}
		for _, part := range []struct{ name, want string }{{"mf", check.snapshot.MF}, {"mf-report", check.snapshot.Report}} {
			got, _, err := t.digest(generationPath(check.id) + "/" + part.name)
			if errors.Is(err, os.ErrNotExist) && part.want == "" {
				continue
			}
			if err != nil || got != part.want {
				return fmt.Errorf("generation file does not match transaction: %s", part.name)
			}
		}
	}
	return nil
}

func (t *Target) recoverFailure(cause error, tx transaction) error {
	if err := t.validateTransaction(tx); err != nil {
		return &StageError{"upgrade_recovery_required", errors.Join(cause, err)}
	}
	if err := t.finish(tx, false); err != nil {
		return &StageError{"upgrade_recovery_required", errors.Join(cause, err)}
	}
	return cause
}

func (t *Target) finish(tx transaction, committed bool) error {
	if committed {
		state, err := t.visibleState()
		if err != nil || state.Generation != tx.New || state.MF != tx.Next.MF || state.Report != tx.Next.Report {
			return fmt.Errorf("active commands disagree with committed generation")
		}
	} else {
		// Restore public entries before removing the old selector.
		for _, part := range []struct {
			name, before string
			id           fileIdentity
		}{
			{"mf", tx.Before.MF, tx.Before.Primary}, {"mf-report", tx.Before.Report, tx.Before.Companion},
		} {
			if err := t.restore(tx, part.name, part.before, part.id); err != nil {
				return err
			}
		}
		if err := t.sync("."); err != nil {
			return err
		}
		if tx.Before.Generation == "" {
			if err := t.root.Remove(active); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	if err := t.sync(stateDir); err != nil {
		return err
	}
	if err := t.root.Remove(journalPath); err != nil {
		return err
	}
	return t.sync(stateDir)
}

func (t *Target) visibleState() (Snapshot, error) {
	copy := *t
	copy.image = nil
	return copy.Snapshot()
}

func (t *Target) restore(tx transaction, name, before string, id fileIdentity) error {
	link, err := t.root.Readlink(name)
	if err == nil {
		if link != active+"/"+name {
			return fmt.Errorf("refusing to replace changed link %s", name)
		}
		if before == "" {
			if name != "mf-report" || tx.Next.Report == "" {
				return fmt.Errorf("unexpected link %s", name)
			}
			return t.root.Remove(name)
		}
		if tx.Before.Generation != "" {
			return nil
		}
		file, err := t.root.Open(generationPath(tx.Old) + "/" + name)
		if err != nil {
			return err
		}
		tmp := stateDir + "/.restore-" + randomID()
		info, err := file.Stat()
		if err != nil {
			return errors.Join(err, file.Close())
		}
		err = errors.Join(t.copy(context.Background(), file, tmp, info.Mode().Perm()), file.Close())
		if err != nil {
			return err
		}
		return t.root.Rename(tmp, name)
	}
	if before == "" && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if tx.Before.Generation == "" && before != "" {
		sum, seen, readErr := t.digest(name)
		// A previous recovery may already have restored the bytes.
		if readErr == nil && sum == before && (seen == id || seen.Device == id.Device) {
			return nil
		}
	}
	return fmt.Errorf("refusing to change unexpected entry %s", name)
}
