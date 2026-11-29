package publish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func deliverLocal(path string, record model.PublicationEvidence, payload string, force bool, persist func(string, model.PublicationEvidence) (bool, error)) (string, error) {
	directory := filepath.Dir(record.Destination)
	if err := os.MkdirAll(directory, 0755); err != nil {
		return "", err
	}
	lock, err := store.AcquireWriteLock(directory)
	if err != nil {
		return "", err
	}
	defer lock.Close()

	durable, attempted := false, false
	commit := func() (bool, error) {
		attempted = true
		if !verifiedDestination(record) {
			return false, fmt.Errorf("could not verify destination bytes: %s", record.Destination)
		}
		if err := (store.OSFilesystem{}).SyncDir(directory); err != nil {
			return false, err
		}
		var err error
		durable, err = persist(path, record)
		return durable, err
	}
	if force {
		mode := os.FileMode(0644)
		if info, statErr := os.Lstat(record.Destination); statErr == nil {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("refusing to replace non-regular file: %s", record.Destination)
			}
			mode = info.Mode().Perm()
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return "", statErr
		}
		err = store.PublishFile(record.Destination, []byte(payload), mode, "", commit)
	} else {
		err = store.PublishNewFile(record.Destination, []byte(payload), 0644, commit)
	}
	switch {
	case err == nil:
		return "", nil
	case durable:
		return "destination and receipt were committed; publication cleanup reported: " + err.Error(), nil
	case !force && !attempted && errors.Is(err, os.ErrExist):
		return "", problem("file_exists", "file already exists: "+record.Destination, "use --force to overwrite")
	default:
		return "", problem("publication_unverified", err.Error(), "check the destination and receipt before retrying")
	}
}

func persistReceipt(path string, record model.PublicationEvidence) (bool, error) {
	return persistReceiptWithSync(path, record, (store.OSFilesystem{}).SyncDir)
}

func persistReceiptWithSync(path string, record model.PublicationEvidence, sync func(string) error) (bool, error) {
	raw, err := evidenceBytes(record)
	if err != nil {
		return false, err
	}
	durable := false
	err = store.PublishFile(path, raw, 0600, "", func() (bool, error) {
		err := sync(filepath.Dir(path))
		durable = err == nil
		return durable, err
	})
	return durable, err
}
