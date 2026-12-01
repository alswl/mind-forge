package preview

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// WorktreeRelative resolves aliases up to the physical worktree root and keeps
// the suffix lexical for OpenRegular to check for symlinks.
func WorktreeRelative(root, input string) (string, bool) {
	input = filepath.Clean(input)
	if name, err := filepath.Rel(root, input); err == nil && filepath.IsLocal(name) {
		return name, true
	}

	separator := string(filepath.Separator)
	physical := separator
	pending := strings.Split(filepath.Dir(input), separator)
	const maxSymlinks = 255
	links := 0
	for len(pending) > 0 && physical != root {
		var component string
		component, pending = pending[0], pending[1:]
		switch component {
		case "", ".":
			continue
		case "..":
			physical = filepath.Dir(physical)
			continue
		}
		next := filepath.Join(physical, component)
		info, err := os.Lstat(next)
		if err != nil {
			return "", false
		}
		if info.Mode()&os.ModeSymlink != 0 {
			links++
			target, err := os.Readlink(next)
			if err != nil || links > maxSymlinks {
				return "", false
			}
			if filepath.IsAbs(target) {
				physical = separator
			}
			pending = append(strings.Split(target, separator), pending...)
			continue
		}
		if !info.IsDir() {
			return "", false
		}
		physical = next
	}
	if physical != root {
		return "", false
	}
	for _, component := range pending {
		if component == ".." {
			return "", false
		}
	}
	return filepath.Join(append(pending, filepath.Base(input))...), true
}

func OpenRegular(root *os.Root, name string) (*os.File, error) {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name {
		return nil, fs.ErrInvalid
	}
	current := ""
	for component := range strings.SplitSeq(name, string(filepath.Separator)) {
		if strings.EqualFold(component, ".git") {
			return nil, fs.ErrPermission
		}
		current = filepath.Join(current, component)
		info, err := root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%q is a symbolic link: %w", current, fs.ErrPermission)
		}
		if current == name && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%q is not a regular file: %w", name, fs.ErrInvalid)
		}
	}
	// Nonblocking open avoids waiting on a FIFO substituted after Lstat.
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && info.Mode().IsRegular() {
		return file, nil
	}
	if err == nil {
		err = fs.ErrInvalid
	}
	return nil, errors.Join(err, file.Close())
}

func ReadRegular(root *os.Root, name string) ([]byte, error) {
	file, err := OpenRegular(root, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}
