package deck

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	dal "github.com/alswl/mind-forge/pkg/dal/report"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type outputIdentity struct {
	parent, target os.FileInfo
}

func inspectTarget(root *os.Root, relative string) (outputIdentity, error) {
	if err := dal.Check(root, relative, true); err != nil {
		return outputIdentity{}, err
	}
	parent, err := root.Lstat(filepath.Dir(relative))
	if errors.Is(err, os.ErrNotExist) {
		return outputIdentity{}, nil
	}
	if err != nil {
		return outputIdentity{}, err
	}
	if !parent.IsDir() {
		return outputIdentity{}, fmt.Errorf("%s: expected an output directory", relative)
	}
	target, err := regularTarget(root, relative)
	return outputIdentity{parent: parent, target: target}, err
}

func regularTarget(root *os.Root, relative string) (os.FileInfo, error) {
	info, err := root.Lstat(relative)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.Mode().IsRegular() || !ok || stat.Nlink != 1 {
		return nil, fmt.Errorf("%s: expected a regular output file with one hard link", relative)
	}
	return info, nil
}

func createOutputParents(root *os.Root, relative string) error {
	current := "."
	for part := range strings.SplitSeq(filepath.Dir(relative), string(filepath.Separator)) {
		current = filepath.Join(current, part)
		if err := dal.Check(root, current, true); err != nil {
			return err
		}
		if err := root.Mkdir(current, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	return dal.Check(root, relative, true)
}

func publishDeck(ctx context.Context, root *os.Root, relative string, previous outputIdentity, raw []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := createOutputParents(root, relative); err != nil {
		return "", err
	}
	path := filepath.Dir(relative)
	dir, err := root.OpenRoot(path)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	lock, err := store.AcquireWriteLock(dir.Name())
	if err != nil {
		var conflict *output.Error
		if errors.As(err, &conflict) && conflict.Kind == "write_locked" {
			return "", &output.Error{Kind: "write_locked", Message: "deck output directory is busy; retry the build", Cause: err}
		}
		return "", err
	}
	defer lock.Close()
	p := &publication{ctx: ctx, root: root, dir: dir, relative: relative, previous: previous}
	if err := p.validate(); err != nil {
		return "", err
	}
	return writeDeck(p, relative, raw)
}

type deckWriter interface {
	store.AtomicFilesystem
	didPublish() bool
}

func writeDeck(filesystem deckWriter, relative string, raw []byte) (string, error) {
	err := (store.AtomicWriter{Filesystem: filesystem}).Write(filepath.Base(relative), raw, 0644)
	if err != nil && filesystem.didPublish() {
		return fmt.Sprintf("published %s but could not finish syncing or cleaning up: %v", relative, err), nil
	}
	return "", err
}

type publication struct {
	ctx       context.Context
	root      *os.Root
	dir       *os.Root
	relative  string
	previous  outputIdentity
	published bool
}

func (p *publication) didPublish() bool { return p.published }

func (p *publication) validate() error {
	if err := p.ctx.Err(); err != nil {
		return err
	}
	project, err := os.Lstat(p.root.Name())
	if err != nil || !project.IsDir() {
		return fmt.Errorf("project directory changed")
	}
	openedRoot, err := p.root.Stat(".")
	if err != nil || !os.SameFile(project, openedRoot) {
		return fmt.Errorf("project directory changed")
	}
	current, err := inspectTarget(p.root, p.relative)
	if err != nil {
		return err
	}
	opened, err := p.dir.Stat(".")
	if err != nil || !sameIdentity(current.parent, opened) ||
		(p.previous.parent != nil && !sameIdentity(current.parent, p.previous.parent)) {
		return fmt.Errorf("output directory changed during build")
	}
	if !sameIdentity(current.target, p.previous.target) {
		return &output.Error{Kind: "write_locked", Message: "deck output changed during build; retry the build"}
	}
	return nil
}

func sameIdentity(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b)
}

func (p *publication) Lstat(name string) (os.FileInfo, error) { return p.dir.Lstat(name) }

func (p *publication) CreateTemp(_ string, pattern string) (store.AtomicFile, error) {
	name := strings.TrimSuffix(pattern, "*") + rand.Text()
	file, err := p.dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (p *publication) Rename(from, to string) error {
	if err := p.validate(); err != nil {
		return err
	}
	if err := p.dir.Rename(filepath.Base(from), to); err != nil {
		return err
	}
	p.published = true
	return nil
}

func (p *publication) Remove(name string) error { return p.dir.Remove(filepath.Base(name)) }

func (p *publication) SyncDir(_ string) error {
	dir, err := p.dir.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
