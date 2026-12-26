package content

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type ScannedProject struct{ Name, Path string }

func ScanProjects(root, container string) ([]ScannedProject, error) {
	directory := strings.Trim(container, "/")
	base := root
	if directory != "" && directory != "." {
		base = filepath.Join(root, directory)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ScannedProject{}, nil
		}
		return nil, err
	}
	result := []ScannedProject{}
	for _, entry := range entries {
		path := filepath.Join(base, entry.Name())
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
			continue
		}
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(path, "mind.yaml")); err == nil {
			result = append(result, ScannedProject{Name: entry.Name(), Path: store.ProjectRelativePath(container, entry.Name())})
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return result, nil
}

func ReconcileProjectDocs(project string, dryRun bool, now time.Time) ([]string, []string, error) {
	config, err := ConfigFor(project)
	if err != nil {
		return nil, nil, err
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return nil, nil, err
	}
	scanned, err := ScanArticleDocs(project, config)
	if err != nil {
		return nil, nil, err
	}
	path := filepath.Join(project, "mind-index.yaml")
	document, err := store.ReadIndex(path, false)
	if err != nil {
		return nil, nil, err
	}
	diff := ArticleDiff(document.Value, scanned, layout.Articles)
	added, removed := []string{}, []string{}
	remove := map[string]bool{}
	for _, item := range diff.Removed {
		info, err := statIfPresent(joinProjectPath(project, item.Path))
		if err != nil {
			return nil, nil, err
		}
		if info == nil {
			removed = append(removed, item.Path)
			remove[item.Path] = true
		}
	}
	if len(diff.Added) == 0 && len(removed) == 0 {
		return added, removed, nil
	}

	// A live article outside the scan can still occupy a new article's YAML key.
	items := []model.Article{}
	if document.Value.Articles != nil {
		for _, item := range *document.Value.Articles {
			if !remove[item.Path] {
				items = append(items, item)
			}
		}
	}
	timestamp := articleTimestamp(now)
	for _, item := range diff.Added {
		target := scannedArticlePath(item, layout.Articles)
		added = append(added, target)
		items = append(items, freshArticle(project, target, item.Title, timestamp))
	}
	if err := validateArticleIndexPaths(items); err != nil {
		return nil, nil, err
	}
	updated := document.Value
	updated.Articles = &items
	if err := document.Write(path, updated, dryRun); err != nil {
		return nil, nil, err
	}
	return added, removed, nil
}

// A failed lookup is not sufficient evidence to prune a registration.
func statIfPresent(path string) (os.FileInfo, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, &output.Error{Kind: "io", Message: err.Error(), Cause: err}
	}
	return info, nil
}

func joinProjectPath(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}
func pathExists(path string) bool { _, err := os.Stat(path); return err == nil }

func scanIndexProjects(root string, manifest model.Manifest) ([]ScannedProject, error) {
	scanned, err := ScanProjects(root, manifest.ProjectsDir)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(scanned))
	for _, item := range scanned {
		seen[filepath.Clean(item.Path)] = true
	}
	// Explicit registrations may live outside projects_dir in any layout.
	for _, entry := range manifest.Projects {
		path := filepath.Clean(entry.Path)
		if entry.ArchivedAt != nil || seen[path] {
			continue
		}
		info, err := statIfPresent(filepath.Join(joinProjectPath(root, path), "mind.yaml"))
		if err != nil {
			return nil, err
		}
		if info == nil || !info.Mode().IsRegular() {
			continue
		}
		scanned = append(scanned, ScannedProject{Name: entry.Name, Path: entry.Path})
		seen[path] = true
	}
	return scanned, nil
}

func IndexProjects(root string, dryRun bool, now time.Time) (output.VerbResult, []string, error) {
	result := output.VerbResult{Verb: output.Index, Kind: "project", DryRun: dryRun, Details: map[string]any{}}
	manifest, err := loadManifest(root)
	if err != nil {
		return result, nil, err
	}
	scanned, err := scanIndexProjects(root, manifest)
	if err != nil {
		return result, nil, err
	}
	// Validate every project before the first reconciliation can write an index.
	type target struct {
		directory string
		managed   bool
	}
	targets := make(map[string]target, len(scanned))
	for _, entry := range scanned {
		key := filepath.Clean(entry.Path)
		project, err := store.CanonicalWithin(root, joinProjectPath(root, key))
		if err != nil {
			return result, nil, err
		}
		config, err := ConfigFor(project)
		if err != nil {
			return result, nil, err
		}
		targets[key] = target{directory: project, managed: config.ContentLayout != nil}
	}
	changes := compareProjects(manifest, scanned, now)
	next := reconcileProjects(manifest, changes)
	identities := projectIdentities(next.Projects)
	addedProjects, removedProjects := changes.added, changes.removed
	articleAdded, articleRemoved := []any{}, []any{}
	warnings := []string{}
	for _, entry := range scanned {
		key := filepath.Clean(entry.Path)
		project, identity := targets[key], identities[key]
		if project.managed {
			if _, err := ReconcileContent(root, project.directory, dryRun); err != nil {
				return result, warnings, err
			}
			continue
		}
		added, removed, err := ReconcileProjectDocs(project.directory, dryRun, now)
		if err != nil {
			warnings = append(warnings, "skipped article reconcile for project '"+identity+"': "+err.Error())
			continue
		}
		for _, path := range added {
			articleAdded = append(articleAdded, map[string]any{"identity": path, "path": path, "project": identity})
		}
		for _, path := range removed {
			articleRemoved = append(articleRemoved, map[string]any{"identity": path, "path": path, "project": identity})
		}
	}
	added, removed := []any{}, []any{}
	kept := len(next.Projects) - len(addedProjects)
	if dryRun {
		for _, entry := range addedProjects {
			added = append(added, entry)
		}
		for _, entry := range removedProjects {
			removed = append(removed, entry)
		}
	} else {
		entries := next.Projects
		if err := store.WriteManifest(filepath.Join(root, "minds.yaml"), next); err != nil {
			return result, warnings, err
		}
		for _, entry := range entries {
			added = append(added, map[string]any{"identity": identities[filepath.Clean(entry.Path)], "path": entry.Path})
		}
		kept = len(entries)
	}
	added = append(added, articleAdded...)
	removed = append(removed, articleRemoved...)
	result.Details = map[string]any{"added": added, "removed": removed, "kept_count": kept, "scanned_count": len(scanned), "minds_path": filepath.Join(root, "minds.yaml")}
	return result, warnings, nil
}
