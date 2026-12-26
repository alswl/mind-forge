package source

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type DiskSource struct {
	Path       string
	SourceKind *string
}

func Scan(project string) ([]DiskSource, error) {
	layout, err := projectLayout(project)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(project, layout.Sources)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return []DiskSource{}, nil
	} else if err != nil {
		return nil, err
	}
	files := []DiskSource{}
	active := map[string]bool{}
	var walk func(string) error
	walk = func(directory string) error {
		canonical, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return err
		}
		if active[canonical] {
			return fmt.Errorf("filesystem walk error: directory loop at %s", directory)
		}
		active[canonical] = true
		defer delete(active, canonical)
		entries, err := os.ReadDir(directory)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if directory == base && entry.Name() == store.CollectionDirectory {
				continue
			}
			name := filepath.Join(directory, entry.Name())
			info, err := os.Stat(name)
			if err != nil {
				return fmt.Errorf("filesystem walk error: %w", err)
			}
			if info.IsDir() {
				if err := walk(name); err != nil {
					return err
				}
				continue
			}
			if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "Thumbs.db" {
				continue
			}
			if !info.Mode().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			rel, err := filepath.Rel(project, name)
			if err != nil {
				return err
			}
			item := DiskSource{Path: filepath.ToSlash(rel)}
			local, err := filepath.Rel(base, name)
			if err != nil {
				return err
			}
			first, _, _ := strings.Cut(filepath.ToSlash(local), "/")
			for _, kind := range []string{"yuque", "meeting", "misc"} {
				if first == kind {
					value := kind
					item.SourceKind = &value
				}
			}
			files = append(files, item)
		}
		return nil
	}
	if err := walk(base); err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

func requireSourcesDirectory(project string) error {
	layout, err := projectLayout(project)
	if err != nil {
		return err
	}
	directory := filepath.Join(project, layout.Sources)
	if _, err := os.Stat(directory); os.IsNotExist(err) {
		return output.Usage("project has no "+layout.Sources+"/ directory at '"+directory+"'", "preview missing directory repairs with `mf project lint -p <PROJECT> --rule missing_directory --fix --dry-run`")
	} else {
		return err
	}
}

func fileKind(kind string) bool { return kind == "file" || kind == "pdf" }

func (service Service) Reconcile(project string, dryRun bool) (model.SourceIndexReport, error) {
	report := model.SourceIndexReport{Added: model.JSONArray[model.SourceIndexEntry]{}, Removed: model.JSONArray[model.SourceIndexEntry]{}, DryRun: dryRun}
	if err := requireSourcesDirectory(project); err != nil {
		return report, err
	}
	document, err := readIndex(project)
	if err != nil {
		return report, err
	}
	items := sourceEntries(document.Value)
	disk, err := Scan(project)
	if err != nil {
		return report, err
	}
	paths := map[string]DiskSource{}
	for _, file := range disk {
		paths[file.Path] = file
	}
	indexedPaths := map[string]bool{}
	names := map[string]bool{}
	localNames := map[string]bool{}
	legacyURLPaths := map[string]string{}
	layout, err := projectLayout(project)
	if err != nil {
		return report, err
	}
	reserved := filepath.ToSlash(filepath.Join(layout.Sources, store.CollectionDirectory)) + "/"
	for _, item := range items {
		names[item.Name] = true
		if item.Collection == nil && !fileKind(item.Kind) {
			if item.Path != nil {
				legacyURLPaths[*item.Path] = item.Name
			}
			report.KeptCount++
			continue
		}
		localNames[item.Name] = true
		if item.Path == nil {
			if item.Collection == nil {
				return report, fmt.Errorf("file-type source '%s' has no path field", item.Name)
			}
			report.Removed = append(report.Removed, model.SourceIndexEntry{Name: item.Name, Kind: item.Kind})
			continue
		}
		indexedPaths[*item.Path] = true
		_, exists := paths[*item.Path]
		if item.Collection != nil || strings.HasPrefix(filepath.ToSlash(filepath.Clean(*item.Path)), reserved) {
			file := joinPath(project, *item.Path)
			if item.Collection != nil {
				file, err = store.CollectionPath(project, *item.Path)
				if err != nil {
					return report, err
				}
			}
			info, statErr := os.Stat(file)
			if statErr != nil && !os.IsNotExist(statErr) {
				return report, statErr
			}
			exists = statErr == nil && info.Mode().IsRegular()
		}
		if exists {
			report.KeptCount++
		} else {
			report.Removed = append(report.Removed, model.SourceIndexEntry{Name: item.Name, Kind: item.Kind, Path: *item.Path})
		}
	}
	for _, file := range disk {
		if indexedPaths[file.Path] {
			continue
		}
		name, err := DeriveNameFromPath(file.Path)
		if err != nil {
			continue
		}
		entry := model.SourceIndexEntry{Name: name, Kind: InferFileKind(file.Path), Path: file.Path}
		// Keep legacy URL snapshot adoption on its existing path.
		legacySnapshot := legacyURLPaths[file.Path] == name && !localNames[name]
		if names[name] && !legacySnapshot {
			report.Conflicts = append(report.Conflicts, entry)
			continue
		}
		names[name] = true
		localNames[name] = true
		report.Added = append(report.Added, entry)
	}
	if !dryRun && len(report.Added) > 0 {
		keys := map[string]bool{}
		for _, item := range items {
			key := item.Name
			if item.Path != nil {
				key = *item.Path
			}
			if keys[key] {
				return report, output.Usage("duplicate Source index key '"+key+"'", "resolve the duplicate registrations before indexing")
			}
			keys[key] = true
		}
		updatedItems := items
		now := service.timestamp()
		for _, entry := range report.Added {
			path := entry.Path
			updatedItems = append(updatedItems, model.Source{Name: entry.Name, Kind: entry.Kind, SourceKind: paths[path].SourceKind, Path: &path, Tags: model.JSONArray[string]{}, AddedAt: now, UpdatedAt: now})
		}
		updated := document.Value
		updated.Sources = &updatedItems
		if _, err := service.save(project, document, updated); err != nil {
			return report, err
		}
	}
	sort.SliceStable(report.Added, func(i, j int) bool { return report.Added[i].Name < report.Added[j].Name })
	sort.SliceStable(report.Removed, func(i, j int) bool { return report.Removed[i].Name < report.Removed[j].Name })
	return report, nil
}

func (service Service) Clean(project string, dryRun bool) (model.SourceIndexReport, error) {
	report := model.SourceIndexReport{Added: model.JSONArray[model.SourceIndexEntry]{}, Removed: model.JSONArray[model.SourceIndexEntry]{}, DryRun: dryRun}
	if err := requireSourcesDirectory(project); err != nil {
		return report, err
	}
	document, err := readIndex(project)
	if err != nil {
		return report, err
	}
	kept := []model.Source{}
	for _, item := range sourceEntries(document.Value) {
		if item.Collection != nil || !fileKind(item.Kind) {
			kept = append(kept, item)
			continue
		}
		if item.Path == nil {
			return report, fmt.Errorf("file-type source '%s' has no path field", item.Name)
		}
		if _, err := os.Stat(joinPath(project, *item.Path)); err == nil {
			kept = append(kept, item)
		} else {
			report.Removed = append(report.Removed, model.SourceIndexEntry{Name: item.Name, Kind: item.Kind, Path: *item.Path})
		}
	}
	report.KeptCount = uint64(len(kept))
	if !dryRun && len(report.Removed) > 0 {
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].Name < kept[j].Name })
		updated := document.Value
		updated.Sources = &kept
		if _, err := service.save(project, document, updated); err != nil {
			return report, err
		}
	}
	sort.SliceStable(report.Removed, func(i, j int) bool { return report.Removed[i].Name < report.Removed[j].Name })
	return report, nil
}
