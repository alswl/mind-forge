package content

import (
	"path/filepath"
	"sort"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
)

type projectIndexChanges struct {
	added, removed []model.ProjectEntry
	moved          map[string]string
}

func compareProjects(manifest model.Manifest, scanned []ScannedProject, now time.Time) projectIndexChanges {
	changes := projectIndexChanges{moved: map[string]string{}}
	registered, found := map[string]bool{}, map[string]bool{}
	oldNames, newNames := map[string]int{}, map[string]int{}
	byName := map[string]string{}
	for _, entry := range manifest.Projects {
		registered[filepath.Clean(entry.Path)] = true
		oldNames[entry.Name]++
	}
	for _, entry := range scanned {
		found[filepath.Clean(entry.Path)] = true
		newNames[entry.Name]++
		byName[entry.Name] = entry.Path
	}
	for _, entry := range manifest.Projects {
		path := filepath.Clean(entry.Path)
		if found[path] {
			continue
		}
		// Only legacy records have a stored name and creation timestamp.
		// A unique relocation must never claim another registration's path.
		target := byName[entry.Name]
		if entry.CreatedAt != "" && oldNames[entry.Name] == 1 && newNames[entry.Name] == 1 && !registered[filepath.Clean(target)] {
			changes.moved[path] = target
			registered[filepath.Clean(target)] = true
			continue
		}
		changes.removed = append(changes.removed, entry)
	}
	for _, entry := range scanned {
		if !registered[filepath.Clean(entry.Path)] {
			changes.added = append(changes.added, model.ProjectEntry{Name: entry.Name, Path: entry.Path, CreatedAt: articleTimestamp(now)})
		}
	}
	sort.SliceStable(changes.added, func(i, j int) bool { return changes.added[i].Name < changes.added[j].Name })
	return changes
}

func reconcileProjects(manifest model.Manifest, changes projectIndexChanges) model.Manifest {
	removed := map[string]bool{}
	for _, entry := range changes.removed {
		removed[filepath.Clean(entry.Path)] = true
	}
	projects := model.JSONArray[model.ProjectEntry]{}
	for _, entry := range manifest.Projects {
		path := filepath.Clean(entry.Path)
		if removed[path] {
			continue
		}
		if target, exists := changes.moved[path]; exists {
			entry.Path = target
		}
		projects = append(projects, entry)
	}
	manifest.Projects = append(projects, changes.added...)
	return manifest
}
