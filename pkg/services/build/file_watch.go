package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/fsnotify/fsnotify"
)

const fileSaveDebounce = 100 * time.Millisecond

// Watch registers before building so a save during the initial build is queued.
// One loop owns the timer, builds, and result reporting.
func (build FileBuild) Watch(ctx context.Context, report func(FileArtifact, error) error) error {
	return build.watch(ctx, func() error {
		artifact, err := build.Execute(ctx)
		if ctx.Err() != nil {
			return nil
		}
		return report(artifact, err)
	}, func(err error) error { return report(FileArtifact{}, err) })
}

func (build FileBuild) watch(ctx context.Context, execute func() error, reportError func(error) error) error {
	if ctx.Err() != nil {
		return nil
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(build.Source))
	if err != nil {
		return build.watchError(err)
	}
	watcher, err := fsnotify.NewBufferedWatcher(64)
	if err != nil {
		return build.watchError(err)
	}
	defer watcher.Close()
	if err := watcher.Add(parent); err != nil {
		return build.watchError(err)
	}
	source := filepath.Join(parent, filepath.Base(build.Source))
	var target string
	rebuild := func() error {
		if err := updateFileWatchTarget(watcher, source, &target); err != nil {
			if err := reportError(build.watchError(err)); err != nil {
				return err
			}
		}
		return execute()
	}
	if err := rebuild(); err != nil {
		return err
	}

	timer := time.NewTimer(fileSaveDebounce)
	timer.Stop()
	defer timer.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return nil
		case event, open := <-watcher.Events:
			if !open {
				return build.watchError(errors.New("filesystem event stream closed"))
			}
			if event.Name == parent && event.Has(fsnotify.Remove|fsnotify.Rename) {
				return build.watchError(fmt.Errorf("source directory was removed or renamed: %s", parent))
			}
			if sameWatchPath(event.Name, source) || sameWatchPath(event.Name, target) ||
				(target != "" && event.Name == filepath.Dir(target) && event.Has(fsnotify.Remove|fsnotify.Rename)) {
				timer.Reset(fileSaveDebounce)
			}
		case err, open := <-watcher.Errors:
			if !open {
				return build.watchError(errors.New("filesystem event stream closed"))
			}
			if err := reportError(build.watchError(err)); err != nil {
				return err
			}
			timer.Reset(fileSaveDebounce)
		case <-timer.C:
			if err := rebuild(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (build FileBuild) watchError(err error) error {
	return &output.Error{Kind: "build_file_watch_failed", Message: fmt.Sprintf("watch %q: %v", build.Source, err), Cause: err}
}

func sameWatchPath(event, path string) bool {
	if path == "" {
		return false
	}
	if event == path {
		return true
	}
	if !strings.EqualFold(event, path) {
		return false
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	other, otherErr := os.Lstat(event)
	return err == nil && otherErr == nil && os.SameFile(info, other)
}

// A symlink can be saved through either its own directory entry or its target.
// Keep the last target registered while it is temporarily missing.
func updateFileWatchTarget(watcher *fsnotify.Watcher, source string, target *string) error {
	current, err := filepath.EvalSymlinks(source)
	if errors.Is(err, os.ErrNotExist) {
		// A target may be missing at startup. Watch its parent if it exists.
		if link, readErr := os.Readlink(source); readErr == nil {
			if !filepath.IsAbs(link) {
				link = filepath.Join(filepath.Dir(source), link)
			}
			var parent string
			parent, err = filepath.EvalSymlinks(filepath.Dir(link))
			current = filepath.Join(parent, filepath.Base(link))
		}
	}
	if err != nil || current == *target {
		return nil
	}
	sourceDir := filepath.Dir(source)
	currentDir := filepath.Dir(current)
	previousDir := filepath.Dir(*target)
	if currentDir != sourceDir && currentDir != previousDir {
		if err := watcher.Add(currentDir); err != nil {
			return err
		}
	}
	if *target != "" && previousDir != sourceDir && previousDir != currentDir {
		if err := watcher.Remove(previousDir); err != nil && !errors.Is(err, fsnotify.ErrNonExistentWatch) {
			return err
		}
	}
	*target = current
	return nil
}
