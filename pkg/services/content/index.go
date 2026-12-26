package content

import (
	"errors"
	"fmt"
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
	base, err := store.CanonicalWithin(root, base)
	if err != nil {
		return nil, err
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
		dir, err := checkedProjectDirectory(root, path)
		if err != nil {
			return nil, fmt.Errorf("checking %s: %w", filepath.Join(path, "mind.yaml"), err)
		}
		info, err := statIfPresent(filepath.Join(dir, "mind.yaml"))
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
	return IndexProjectsRequest(root, root, nil, dryRun, now)
}

// Only a repository scan can prove that other registrations are stale.
type projectIndexPlan struct {
	scanned  []ScannedProject
	changes  projectIndexChanges
	next     *model.Manifest
	previous []model.ProjectEntry
}

func planProjectIndex(root, cwd string, selector *string, now time.Time) (projectIndexPlan, error) {
	manifest, err := loadManifest(root)
	if err != nil {
		return projectIndexPlan{}, err
	}
	if selector != nil {
		dir, err := app.ResolveProjectInManifest(root, selector, cwd, false, manifest)
		if err != nil {
			return projectIndexPlan{}, err
		}
		path, err := filepath.Rel(canonicalPath(root), dir)
		if err != nil {
			return projectIndexPlan{}, err
		}
		entry := ScannedProject{Name: app.ExplicitProjectPath(path), Path: path}
		return projectIndexPlan{scanned: []ScannedProject{entry}}, nil
	}

	scanned, err := scanIndexProjects(root, manifest)
	if err != nil {
		return projectIndexPlan{}, err
	}
	changes := compareProjects(manifest, scanned, now)
	next := reconcileProjects(manifest, changes)
	return projectIndexPlan{scanned: scanned, changes: changes, next: &next, previous: manifest.Projects}, nil
}

func projectIndexRows(entries []model.ProjectEntry, identities map[string]string) []any {
	rows := make([]any, 0, len(entries))
	for _, entry := range entries {
		rows = append(rows, map[string]any{"identity": identities[filepath.Clean(entry.Path)], "path": entry.Path, "name": entry.Name})
	}
	return rows
}

func IndexProjectsRequest(root, cwd string, selector *string, dryRun bool, now time.Time) (output.VerbResult, []string, error) {
	result := output.VerbResult{Verb: output.Index, Kind: "project", DryRun: dryRun}
	plan, err := planProjectIndex(root, cwd, selector, now)
	if err != nil {
		return result, nil, err
	}
	scope := "all"
	added, removed, projects := []any{}, []any{}, []any{}
	identities := map[string]string{}
	if plan.next != nil {
		identities = projectIdentities(plan.next.Projects)
		projects = projectIndexRows(plan.next.Projects, identities)
		added = projectIndexRows(plan.changes.added, identities)
		removed = projectIndexRows(plan.changes.removed, projectIdentities(plan.previous))
	} else {
		scope = "project"
		selected := plan.scanned[0]
		result.Identity = selected.Name
		identities[selected.Path] = result.Identity
		projects = append(projects, map[string]any{"identity": result.Identity, "path": selected.Path, "name": filepath.Base(selected.Path)})
	}
	// Validate every target before the first reconciliation can write an index.
	type target struct {
		directory, identity string
		managed             bool
	}
	targets := make([]target, 0, len(plan.scanned))
	for _, entry := range plan.scanned {
		project, err := checkedProjectDirectory(root, entry.Path)
		if err != nil {
			return result, nil, err
		}
		config, err := ConfigFor(project)
		if err != nil {
			return result, nil, err
		}
		targets = append(targets, target{directory: project, identity: identities[filepath.Clean(entry.Path)], managed: config.ContentLayout != nil})
	}

	warnings := []string{}
	projections := []map[string]any{}
	for _, project := range targets {
		if project.managed {
			report, err := ReconcileContent(root, project.directory, dryRun)
			if err != nil {
				return result, warnings, err
			}
			// Report changed identities without copying authored content into a repo-wide result.
			for _, issue := range report["differences"].([]map[string]any) {
				if issue["section"] == "outputs" || issue["section"] == "additional" {
					projections = append(projections, map[string]any{
						"project": project.identity, "section": issue["section"],
						"kind": issue["kind"], "identity": issue["identity"],
					})
				}
			}
			continue
		}
		newPaths, stalePaths, err := ReconcileProjectDocs(project.directory, dryRun, now)
		if err != nil {
			if selector != nil {
				return result, warnings, err
			}
			warnings = append(warnings, "skipped article reconcile for project '"+project.identity+"': "+err.Error())
			continue
		}
		for _, path := range newPaths {
			added = append(added, map[string]any{"identity": path, "path": path, "project": project.identity})
		}
		for _, path := range stalePaths {
			removed = append(removed, map[string]any{"identity": path, "path": path, "project": project.identity})
		}
	}

	result.Details = map[string]any{
		"scope": scope, "projects": projects, "added": added, "removed": removed,
		"projection_changes": projections,
		"kept_count":         len(projects) - len(plan.changes.added), "scanned_count": len(targets),
	}
	if plan.next != nil {
		path := filepath.Join(root, "minds.yaml")
		result.Details["minds_path"] = path
		result.Details["moved"] = plan.changes.moved
		changed := len(plan.changes.added)+len(plan.changes.removed)+len(plan.changes.moved) > 0
		if !dryRun && (changed || !pathExists(path)) {
			if err := store.WriteManifest(path, *plan.next); err != nil {
				return result, warnings, err
			}
		}
	}
	return result, warnings, nil
}
