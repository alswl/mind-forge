package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// CaseInsensitivePath probes the spelling of an existing ancestor by a
// read-only lookup on the same filesystem.
func CaseInsensitivePath(path string) bool {
	for current := path; current != filepath.Dir(current); current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil {
			continue
		}
		base := filepath.Base(current)
		for i, char := range base {
			swap := unicode.ToUpper(char)
			if swap == char {
				swap = unicode.ToLower(char)
			}
			if swap == char {
				continue
			}
			alternate := base[:i] + string(swap) + base[i+len(string(char)):]
			other, err := os.Stat(filepath.Join(filepath.Dir(current), alternate))
			return err == nil && os.SameFile(info, other)
		}
	}
	return false
}

func PathsAlias(first, second string) bool {
	if first == second {
		return true
	}
	firstInfo, firstErr := os.Stat(first)
	secondInfo, secondErr := os.Stat(second)
	if firstErr == nil && secondErr == nil {
		return os.SameFile(firstInfo, secondInfo)
	}
	return (errors.Is(firstErr, os.ErrNotExist) || errors.Is(secondErr, os.ErrNotExist)) &&
		strings.EqualFold(first, second) && CaseInsensitivePath(filepath.Dir(first))
}

// FileClaimsOverlap checks destinations that each require a regular file.
func FileClaimsOverlap(first, second string) bool {
	return PathsAlias(first, second) || hasAncestor(first, second) || hasAncestor(second, first)
}

func hasAncestor(path, ancestor string) bool {
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(parent) {
		if PathsAlias(parent, ancestor) {
			return true
		}
		path = parent
	}
	return false
}
