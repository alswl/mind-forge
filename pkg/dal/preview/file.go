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
