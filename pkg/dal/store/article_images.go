package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
)

const ImageStateDirectory = ".mf-article-images"

type ImageRecord struct {
	Version     int    `json:"version"`
	Target      string `json:"target"`
	Owner       string `json:"owner"`
	Rule        string `json:"rule"`
	Attempt     string `json:"attempt"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Digest      string `json:"digest,omitempty"`
}

func FileSHA256(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("digest requires an absolute path")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func ImageStateKey(target string) string {
	sum := sha256.Sum256([]byte(target))
	return hex.EncodeToString(sum[:])
}

func imageStateRoot(project string, create bool) (string, error) {
	root := filepath.Join(project, ImageStateDirectory)
	if create {
		if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		if err := (OSFilesystem{}).SyncDir(project); err != nil {
			return "", err
		}
	}
	if err := imageStateDirectory(root); err != nil {
		return "", err
	}
	return root, nil
}

func imageStateDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("invalid article image state directory: %s", path)
	}
	return nil
}

func ReadImageRecords(project string) ([]ImageRecord, error) {
	root, err := imageStateRoot(project, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var records []ImageRecord
	for _, entry := range entries {
		if len(entry.Name()) != sha256.Size*2 {
			return nil, errors.New("unexpected entry in article image state")
		}
		dir := filepath.Join(root, entry.Name())
		if err := imageStateDirectory(dir); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, "record.json")
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("invalid article image ownership record")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var record ImageRecord
		if json.Unmarshal(data, &record) != nil || record.Version < 1 || record.Target == "" || record.Owner == "" || record.Rule == "" ||
			(ImageStateKey(record.Target) != entry.Name() && ImageStateKey(strings.ToLower(record.Target)) != entry.Name()) {
			return nil, errors.New("invalid article image ownership record")
		}
		if record.Version == 1 {
			switch record.Attempt {
			case "pending", "failed":
			case "success":
				if len(record.Fingerprint) != sha256.Size*2 || len(record.Digest) != sha256.Size*2 {
					return nil, errors.New("invalid article image success record")
				}
			default:
				return nil, errors.New("invalid article image attempt state")
			}
		}
		records = append(records, record)
	}
	return records, nil
}

func LockImageTarget(ctx context.Context, project, key string) (*DirectoryLock, string, error) {
	root, err := imageStateRoot(project, true)
	if err != nil {
		return nil, "", err
	}
	dir := filepath.Join(root, key)
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, "", err
	}
	if err := imageStateDirectory(dir); err != nil {
		return nil, "", err
	}
	if err := (OSFilesystem{}).SyncDir(root); err != nil {
		return nil, "", err
	}
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		lock, err := AcquireWriteLock(dir)
		if err == nil {
			return lock, dir, nil
		}
		var failure *output.Error
		if !errors.As(err, &failure) || failure.Kind != "write_locked" {
			return nil, "", err
		}
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case <-ticker.C:
		}
	}
}

func WriteImageRecord(dir string, record ImageRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return (AtomicWriter{}).Write(filepath.Join(dir, "record.json"), data, 0600)
}

// StageImage creates private renderer scratch outside asset discovery. Promotion
// copies the validated bytes through an atomic write on the target filesystem.
func StageImage(dir string) (string, func(), error) {
	staging, err := os.MkdirTemp(dir, "stage-")
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(staging, "image.png"), func() { _ = os.RemoveAll(staging) }, nil
}
