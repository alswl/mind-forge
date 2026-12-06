//go:build darwin || linux

package upgrade

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alswl/mind-forge/pkg/dal/store"
)

const stateDir = ".mf-upgrade"
const active = stateDir + "/current"
const lockName = ".mf-install.lock"

type fileIdentity struct {
	Device uint64
	Inode  uint64
}

type Target struct {
	Dir     string
	root    *os.Root
	dirInfo os.FileInfo
	image   *fileIdentity
}

func (t *Target) Close() error { return t.root.Close() }

func Locate(explicit string) (*Target, error) {
	var image *fileIdentity
	target := explicit
	if explicit == "" {
		path, id, err := runningImage()
		if err != nil {
			return nil, err
		}
		image = &id
		target = path
	}
	if !filepath.IsAbs(target) || filepath.Base(target) != "mf" {
		return nil, fmt.Errorf("expected an absolute path to mf")
	}
	root := filepath.Dir(target)
	// The kernel can report a generation's real path instead of the public link.
	if explicit == "" && filepath.Base(filepath.Dir(root)) == "generations" &&
		filepath.Base(filepath.Dir(filepath.Dir(root))) == stateDir {
		root = filepath.Dir(filepath.Dir(filepath.Dir(root)))
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	if err := store.CheckLocalFilesystem(root); err != nil {
		return nil, err
	}
	handle, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	info, err := handle.Lstat(".")
	if err != nil {
		handle.Close()
		return nil, err
	}
	if !safeInfo(info, identity(info)) {
		handle.Close()
		return nil, fmt.Errorf("unsafe owner or permissions on %s", root)
	}
	t := &Target{root: handle, Dir: root, dirInfo: info, image: image}
	if err := t.checkDirectory(); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

func identity(info os.FileInfo) fileIdentity {
	stat := info.Sys().(*syscall.Stat_t)
	return fileIdentity{uint64(stat.Dev), uint64(stat.Ino)}
}

func safeInfo(info os.FileInfo, dir fileIdentity) bool {
	stat := info.Sys().(*syscall.Stat_t)
	return int(stat.Uid) == os.Geteuid() && info.Mode().Perm()&0022 == 0 && uint64(stat.Dev) == dir.Device
}

func (t *Target) checkDirectory() error {
	info, err := os.Lstat(t.Dir)
	if err != nil {
		return err
	}
	if !os.SameFile(t.dirInfo, info) || !info.IsDir() || !safeInfo(info, identity(t.dirInfo)) {
		return fmt.Errorf("installation directory changed: %s", t.Dir)
	}
	return nil
}

type Snapshot struct {
	MF         string
	Report     string
	Primary    fileIdentity
	Companion  fileIdentity
	Generation string
}

func (t *Target) Snapshot() (Snapshot, error) {
	if err := t.checkDirectory(); err != nil {
		return Snapshot{}, err
	}
	generation, err := t.current()
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Generation: generation}
	s.MF, s.Primary, err = t.command("mf", generation)
	if err != nil {
		return s, err
	}
	if s.MF == "" {
		return s, fmt.Errorf("mf is missing from %s", t.Dir)
	}
	if t.image != nil && s.Primary != *t.image {
		return s, fmt.Errorf("the visible mf is no longer the executing image")
	}
	s.Report, s.Companion, err = t.command("mf-report", generation)
	return s, err
}

func (t *Target) privateDir(name string) error {
	info, err := t.root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() || !safeInfo(info, identity(t.dirInfo)) || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("unsafe transaction directory: %s", name)
	}
	return nil
}

func (t *Target) current() (string, error) {
	if err := t.privateDir(stateDir); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	value, err := t.root.Readlink(active)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	id, ok := strings.CutPrefix(value, "generations/")
	if !ok || !validID(id) {
		return "", fmt.Errorf("invalid current generation")
	}
	if err := t.privateDir(stateDir + "/generations"); err != nil {
		return "", err
	}
	return id, t.privateDir(generationPath(id))
}

func (t *Target) command(name, generation string) (string, fileIdentity, error) {
	_, err := t.root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", fileIdentity{}, nil
	}
	if err != nil {
		return "", fileIdentity{}, err
	}
	path := name
	if generation != "" {
		value, err := t.root.Readlink(name)
		if err != nil || value != active+"/"+name {
			return "", fileIdentity{}, fmt.Errorf("unexpected managed entry: %s", name)
		}
		path = generationPath(generation) + "/" + name
	}
	sum, id, err := t.digest(path)
	return sum, id, err
}

func (t *Target) digest(path string) (string, fileIdentity, error) {
	info, err := t.root.Lstat(path)
	if err != nil {
		return "", fileIdentity{}, err
	}
	if !info.Mode().IsRegular() || !safeInfo(info, identity(t.dirInfo)) || info.Mode().Perm()&0100 == 0 ||
		info.Size() <= 0 || info.Size() > MaxArchive || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return "", fileIdentity{}, fmt.Errorf("unsafe executable: %s", path)
	}
	file, err := t.root.Open(path)
	if err != nil {
		return "", fileIdentity{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", fileIdentity{}, fmt.Errorf("executable changed: %s", path)
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, MaxArchive+1))
	if err != nil {
		return "", fileIdentity{}, err
	}
	if n != info.Size() {
		return "", fileIdentity{}, fmt.Errorf("executable size changed: %s", path)
	}
	return hex.EncodeToString(hash.Sum(nil)), identity(info), nil
}

func generationPath(id string) string { return stateDir + "/generations/" + id }

func validID(id string) bool {
	raw, err := hex.DecodeString(id)
	return err == nil && len(raw) == 16
}
