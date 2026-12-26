package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

func projectDirectory(root, projectsDir, name string) string {
	directory := strings.Trim(projectsDir, "/")
	if directory == "" || directory == "." {
		return filepath.Join(root, name)
	}
	return filepath.Join(root, directory, name)
}

func resolveProjectName(root, cwd string, manifest model.Manifest, name string) (string, error) {
	var matches []string
	for _, project := range manifest.Projects {
		stripped := strings.TrimPrefix(project.Path, "./")
		if project.Name == name || filepath.Base(stripped) == name || stripped == name {
			if !filepath.IsAbs(stripped) {
				stripped = filepath.Join(root, stripped)
			}
			path, err := store.CanonicalWithin(root, stripped)
			if err != nil {
				return "", err
			}
			matches = append(matches, path)
		}
	}
	fallback, err := store.CanonicalWithin(root, projectDirectory(root, manifest.ProjectsDir, name))
	if err != nil {
		return "", err
	}
	if !slices.Contains(matches, fallback) && exists(filepath.Join(fallback, "mind.yaml")) {
		matches = append(matches, fallback)
	}
	// A caller using --root from another repository can still select by name.
	local, err := store.CanonicalWithin(root, filepath.Join(cwd, name))
	localAdded := err == nil && !slices.Contains(matches, local) && exists(filepath.Join(local, "mind.yaml"))
	if localAdded {
		matches = append(matches, local)
	}
	switch len(matches) {
	case 0:
		return fallback, nil
	case 1:
		return matches[0], nil
	}

	// Multiple registrations or a cwd-relative match can name the same directory.
	boundary := canonical(root)
	candidates := make([]string, len(matches))
	for i, match := range matches {
		candidates[i] = ExplicitProjectPath(repoRelative(boundary, match))
	}
	const hint = "use a path (e.g. './name' for the cwd-relative one, or the full project path) to disambiguate"
	if localAdded && len(candidates) == 2 && candidates[0] != candidates[1] {
		return "", output.Usage(fmt.Sprintf("project selector '%s' is ambiguous: it matches both '%s' and '%s'", name, candidates[0], candidates[1]), hint)
	}
	slices.Sort(candidates)
	candidates = slices.Compact(candidates)
	if len(candidates) == 1 {
		return matches[0], nil
	}
	failure := output.Usage(fmt.Sprintf("project selector '%s' is ambiguous: it matches %q", name, candidates), hint)
	failure.Candidates = &candidates
	return "", failure
}

// ExplicitProjectPath keeps a root-level project distinguishable from a bare
// name when showing selectors relative to the repository root.
func ExplicitProjectPath(path string) string {
	path = filepath.ToSlash(filepath.Clean(path))
	if !strings.Contains(path, "/") && path != "." {
		return "./" + path
	}
	return path
}

func repoRelative(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	if relative == "." {
		return ""
	}
	return relative
}

// ResolveProject permits an absent project only for commands that create one.
// Merely selecting a destination never changes the filesystem.
func ResolveProject(root string, selector *string, cwd string, allowMissing bool) (string, error) {
	manifest := model.DefaultManifest()
	if path := filepath.Join(root, "minds.yaml"); exists(path) {
		loaded, err := store.ReadManifest(path)
		if err != nil {
			return "", err
		}
		manifest = loaded
	}
	return ResolveProjectInManifest(root, selector, cwd, allowMissing, manifest)
}

// ResolveProjectInManifest lets a caller select and update the same manifest.
func ResolveProjectInManifest(root string, selector *string, cwd string, allowMissing bool, manifest model.Manifest) (string, error) {
	if selector == nil {
		current, err := store.CanonicalWithin(root, cwd)
		if err != nil && !errors.Is(err, store.ErrOutsideBoundary) {
			return "", err
		}
		// An external cwd has no current project in this repo. Keep the
		// ordinary no-project result for commands that list the whole repo.
		boundary := canonical(root)
		for current != "" {
			if exists(filepath.Join(current, "mind.yaml")) {
				return current, nil
			}
			parent := filepath.Dir(current)
			if current == boundary || parent == current {
				break
			}
			current = parent
		}
		return "", output.Usage("could not detect current project; run from a project directory or specify --project", "use `mf project list` to see available projects; a path argument must lie inside a project")
	}
	input := *selector
	var candidate string
	if input == "." || input == ".." || strings.ContainsAny(input, "/\\") {
		if err := store.RejectTraversal(input, "repo"); err != nil {
			return "", err
		}
		target := input
		if !filepath.IsAbs(input) {
			target = filepath.Join(canonical(cwd), input)
		}
		path, err := store.CanonicalWithin(root, target)
		if err != nil {
			if failure, ok := err.(*output.Error); ok && errors.Is(failure, store.ErrOutsideBoundary) {
				failure.Display = &output.DiagnosticText{Hint: projectBoundaryHint(root, input)}
			}
			return "", err
		}
		candidate = path
	} else {
		var err error
		candidate, err = resolveProjectName(root, cwd, manifest, input)
		if err != nil {
			return "", err
		}
	}
	if !allowMissing && !exists(filepath.Join(candidate, "mind.yaml")) {
		return "", output.Usage(fmt.Sprintf("project '%s' not found (resolved to '%s')", input, repoRelative(canonical(root), canonical(candidate))), "use `mf project list` to see available projects")
	}
	return candidate, nil
}

func projectBoundaryHint(root, input string) string {
	root = canonical(root)
	relative := "./projects/example"
	intro := "Choose a project inside the selected repo root. Replace ./projects/example with its path."
	if !filepath.IsAbs(input) {
		if path, err := store.CanonicalWithin(root, filepath.Join(root, input)); err == nil && exists(filepath.Join(path, "mind.yaml")) {
			relative = filepath.ToSlash(filepath.Clean(input))
			if relative != "." {
				relative = "./" + relative
			}
			intro = "Relative project paths are resolved from the current directory."
		}
	}
	quote := func(value string) string {
		return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
	}
	return fmt.Sprintf("%s Retry with a relative path from the selected root or an absolute path from any directory. For example:\n"+
		"  (cd %s && mf --root %s --project %s project lint --dry-run)\n"+
		"  mf --root %s --project %s project lint --dry-run",
		intro, quote(root), quote(root), quote(relative), quote(root), quote(filepath.Join(root, relative)))
}
