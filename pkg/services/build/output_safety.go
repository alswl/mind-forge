package build

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

// validateOutput protects author inputs after resolving both leaf and parent
// symlinks. Keep this check shared by planning and execution.
func (p *Prepared) validateOutput() error {
	target, err := store.CanonicalWithin(string(filepath.Separator), p.outputTarget)
	if err != nil {
		return err
	}
	if p.defaultOutputDir != "" {
		rel, err := filepath.Rel(p.defaultOutputDir, target)
		if err != nil {
			return err
		}
		if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return output.Usage("default build output escapes the configured build directory", "choose a separate explicit --out path")
		}
	}
	if target != p.Plan.OutputPath {
		return output.Usage("build output target changed after planning", "retry the build")
	}
	targetInfo, err := os.Stat(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, source := range p.authorSources {
		resolved, err := filepath.EvalSymlinks(source)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(resolved, target)
		if err != nil {
			return err
		}
		if rel == "." || info.IsDir() && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) || targetInfo != nil && os.SameFile(info, targetInfo) {
			return output.Usage("build output overlaps an article source", "choose a separate build output path")
		}
	}
	return nil
}
