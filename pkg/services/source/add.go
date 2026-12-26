package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type AddOptions struct {
	Name, Kind, SourceKind                        *string
	Link, Force, RegisterOnly, DryRun, Collection bool
}

type AddOutcome struct {
	Source           model.Source
	Mode             string
	Replaced         bool
	Changed          bool
	ReplacedLocation *string
}

func (service Service) Add(ctx context.Context, root, project, cwd, input string, options AddOptions) (AddOutcome, error) {
	if options.Collection {
		return service.addCollection(ctx, root, project, cwd, input, options)
	}
	if options.RegisterOnly {
		if options.Link {
			return AddOutcome{}, output.Usage("--register-only cannot be combined with --link", "")
		}
		if ClassifyInput(input) == URLInput {
			return AddOutcome{}, output.Usage("--register-only requires a local file path", "")
		}
	}
	if ClassifyInput(input) == URLInput {
		return service.addURL(ctx, project, input, options)
	}
	layout, err := projectLayout(project)
	if err != nil {
		return AddOutcome{}, err
	}
	sourcesDir := filepath.Join(project, layout.Sources)
	sourcePath, err := ResolveInput(input, project, sourcesDir, cwd, root)
	if err != nil {
		return AddOutcome{}, err
	}
	canonical, err := filepath.EvalSymlinks(sourcePath)
	if err != nil {
		return AddOutcome{}, err
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return AddOutcome{}, err
	}
	if !info.Mode().IsRegular() {
		return AddOutcome{}, output.Usage("source path '"+input+"' must be an existing regular file", "")
	}
	_, insideError := store.CanonicalWithin(sourcesDir, canonical)
	if options.RegisterOnly && insideError != nil {
		return AddOutcome{}, output.Usage("--register-only path must be inside the project's "+layout.Sources+"/ directory", "")
	}
	if !options.RegisterOnly && insideError == nil {
		return AddOutcome{}, output.Usage("source file is already inside the project's "+layout.Sources+"/ directory", "pass --register-only to add the existing file to the source index")
	}
	kind := InferFileKind(canonical)
	if options.Kind != nil && *options.Kind != "auto" {
		kind = *options.Kind
	}
	if kind == "rss" || kind == "web" {
		if options.RegisterOnly {
			return AddOutcome{}, output.Usage("cannot use --file-kind rss or --file-kind web with a local file", "")
		}
		return AddOutcome{}, output.Usage("cannot use --type rss or --type web with a local file input", "pass an http(s):// URL")
	}
	name, err := DeriveNameFromPath(sourcePath)
	if options.Name != nil {
		name, err = *options.Name, nil
	}
	if err != nil {
		return AddOutcome{}, err
	}
	destination := filepath.Join(sourcesDir, kind, filepath.Base(sourcePath))
	relative, err := relativePath(project, destination)
	if err != nil {
		return AddOutcome{}, err
	}
	if options.RegisterOnly {
		relative, err = relativePath(project, canonical)
		if err != nil {
			return AddOutcome{}, err
		}
	}
	if options.RegisterOnly && strings.HasPrefix(relative, filepath.ToSlash(filepath.Join(layout.Sources, store.CollectionDirectory))+"/") {
		return AddOutcome{}, output.Usage("managed bundle files cannot be registered separately", "")
	}
	document, err := readIndex(project)
	if err != nil {
		return AddOutcome{}, err
	}
	items := sourceEntries(document.Value)
	for _, item := range items {
		if item.Path == nil || *item.Path != relative {
			continue
		}
		if item.Name != name {
			if options.RegisterOnly {
				return AddOutcome{}, output.Usage("source path '"+relative+"' is already registered as '"+item.Name+"'", "use the existing source name or update it explicitly")
			}
			return AddOutcome{}, output.Usage("destination '"+relative+"' already holds source '"+item.Name+"'", "choose a unique --name (or remove/rename the existing source first)")
		}
		if options.RegisterOnly && !options.Force {
			return AddOutcome{Source: item, Mode: "register"}, nil
		}
	}
	var suggestion *string
	if options.Name == nil {
		value := SuggestUniqueName(sourcePath, sourcesDir)
		suggestion = &value
	}
	result, updated, err := service.prepareAdd(document.Value, name, kind, options.SourceKind, nil, &relative, options.Force, suggestion)
	if err != nil {
		return AddOutcome{}, err
	}
	if !options.RegisterOnly {
		if err := protectDestination(project, layout.Sources, relative, name, items, options.Force, &result); err != nil {
			return AddOutcome{}, err
		}
	}
	if options.RegisterOnly {
		result.Mode = "register"
		if !options.DryRun {
			_, err = service.save(project, document, updated)
		}
		return result, err
	}
	result.Mode = "copy"
	if options.Link {
		result.Mode = "link"
	}
	if options.DryRun {
		return result, nil
	}
	destination, err = prepareSourceDestination(project, layout.Sources, relative)
	if err != nil {
		return AddOutcome{}, err
	}
	var raw []byte
	if !options.Link {
		raw, err = os.ReadFile(canonical)
		if err != nil {
			return AddOutcome{}, err
		}
	}
	link := ""
	if options.Link {
		link = canonical
	}
	mode := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	if err := publishSource(destination, raw, mode, link, options.Force, func() (bool, error) { return service.save(project, document, updated) }); err != nil {
		return AddOutcome{}, err
	}
	cleanupReplacedSource(project, layout.Sources, name, document.Value, updated)
	return result, nil
}

func (service Service) prepareAdd(index model.Index, name, kind string, sourceKind, url, path *string, force bool, suggestion *string) (AddOutcome, model.Index, error) {
	items := sourceEntries(index)
	pos := -1
	for i, item := range items {
		if item.Name == name {
			pos = i
			break
		}
	}
	if pos >= 0 && (!force || items[pos].Collection != nil) {
		return AddOutcome{}, index, NameCollisionError(name, suggestion)
	}
	now := service.timestamp()
	entry := model.Source{Name: name, Kind: kind, SourceKind: sourceKind, URL: url, Path: path, Tags: model.JSONArray[string]{}, AddedAt: now, UpdatedAt: now}
	result := AddOutcome{Replaced: pos >= 0}
	if pos >= 0 {
		prior := items[pos]
		entry.Tags, entry.AddedAt, entry.Extra = prior.Tags, prior.AddedAt, prior.Extra
		result.ReplacedLocation = prior.Path
		if result.ReplacedLocation == nil && url != nil {
			result.ReplacedLocation = prior.URL
		}
		items = append(items[:pos], items[pos+1:]...)
		items = append(items, entry)
	} else {
		items = append(items, entry)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	result.Source = entry
	index.Sources = &items
	return result, index, nil
}

func (service Service) addURL(ctx context.Context, project, input string, options AddOptions) (AddOutcome, error) {
	if err := ValidateURL(input); err != nil {
		return AddOutcome{}, err
	}
	if options.Name == nil {
		return AddOutcome{}, output.Usage("URL sources require an explicit --name", "pass --name <STRING>")
	}
	kind := "web"
	if options.Kind != nil && *options.Kind != "auto" {
		kind = *options.Kind
	}
	if kind == "pdf" || kind == "file" {
		return AddOutcome{}, output.Usage("cannot use --type "+kind+" with a URL input", "download the file first, then add the local path")
	}
	layout, err := projectLayout(project)
	if err != nil {
		return AddOutcome{}, err
	}
	relative := filepath.ToSlash(filepath.Join(layout.Sources, kind, *options.Name+"."+FileExtensionForURL(input, kind)))
	document, err := readIndex(project)
	if err != nil {
		return AddOutcome{}, err
	}
	result, updated, err := service.prepareAdd(document.Value, *options.Name, kind, options.SourceKind, &input, &relative, options.Force, nil)
	if err != nil {
		return AddOutcome{}, err
	}
	if err := protectDestination(project, layout.Sources, relative, *options.Name, sourceEntries(document.Value), options.Force, &result); err != nil {
		return AddOutcome{}, err
	}
	result.Mode = "url"
	if options.DryRun {
		return result, nil
	}
	acquire := service.Acquire
	if acquire == nil {
		acquire = AcquireHTTP
	}
	raw, err := acquire(ctx, input, DefaultAcquisitionOptions())
	if err != nil {
		return AddOutcome{}, err
	}
	destination, err := prepareSourceDestination(project, layout.Sources, relative)
	if err != nil {
		return AddOutcome{}, err
	}
	if err := publishSource(destination, raw, 0644, "", options.Force, func() (bool, error) { return service.save(project, document, updated) }); err != nil {
		return AddOutcome{}, err
	}
	cleanupReplacedSource(project, layout.Sources, *options.Name, document.Value, updated)
	return result, nil
}

func joinPath(project, relative string) string {
	if filepath.IsAbs(relative) {
		return relative
	}
	return filepath.Join(project, relative)
}

// Index ownership and filesystem occupancy are separate collision checks.
func protectDestination(project, sources, relative, name string, items []model.Source, force bool, result *AddOutcome) error {
	if _, err := managedSourceEntry(project, sources, relative); err != nil {
		return err
	}
	for _, item := range items {
		if item.Path != nil && item.Name != name && sameSourceEntry(project, *item.Path, relative) {
			return output.Usage("destination '"+relative+"' already holds source '"+item.Name+"'", "choose another destination")
		}
	}
	_, err := os.Lstat(joinPath(project, relative))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !force {
		return output.Usage("destination '"+relative+"' already exists", "pass --force to replace the existing file")
	}
	result.Replaced = true
	return nil
}

func publishSource(destination string, raw []byte, mode os.FileMode, link string, force bool, commit func() (bool, error)) error {
	if force {
		return store.PublishFile(destination, raw, mode, link, commit)
	}
	if link != "" {
		return store.PublishNewSymlink(destination, link, commit)
	}
	return store.PublishNewFile(destination, raw, mode, commit)
}

// Resolve parents, not the final entry: replacing a source symlink must never
// follow it to the author's original file.
func managedSourceEntry(project, sources, relative string) (string, error) {
	canonicalProject, err := filepath.EvalSymlinks(project)
	if err != nil {
		return "", err
	}
	canonicalProject, err = filepath.Abs(canonicalProject)
	if err != nil {
		return "", err
	}
	boundary := filepath.Join(canonicalProject, sources)
	target := joinPath(project, relative)
	lexical, err := filepath.Rel(filepath.Join(project, sources), target)
	if err != nil || !sourceChildPath(lexical) {
		return "", output.Usage("source path is outside the effective sources layout", "")
	}
	parent, err := store.CanonicalWithin(canonicalProject, filepath.Dir(target))
	if err != nil {
		return "", err
	}
	resolved := filepath.Join(parent, filepath.Base(target))
	child, err := filepath.Rel(boundary, resolved)
	if err != nil || !sourceChildPath(child) {
		return "", output.Usage("source parent resolves outside the effective sources layout", "")
	}
	return resolved, nil
}

func sourceChildPath(relative string) bool {
	return relative != "." && relative != ".." && !filepath.IsAbs(relative) && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func cleanupReplacedSource(project, sources, name string, prior, updated model.Index) {
	for _, entry := range sourceEntries(prior) {
		// ReplacedLocation can be a URL for display. Only an actual Path is
		// eligible for local cleanup, and only within the current sources layout.
		if entry.Name != name || entry.Path == nil {
			continue
		}
		target, err := managedSourceEntry(project, sources, *entry.Path)
		if err != nil {
			return
		}
		for _, current := range sourceEntries(updated) {
			if current.Path == nil {
				continue
			}
			if sameSourceEntry(project, *current.Path, *entry.Path) {
				return
			}
		}
		info, err := os.Lstat(target)
		if err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			_ = os.Remove(target)
		}
		return
	}
}

func prepareSourceDestination(project, sources, relative string) (string, error) {
	destination, err := managedSourceEntry(project, sources, relative)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return "", err
	}
	return managedSourceEntry(project, sources, relative)
}

func sameSourceEntry(project, left, right string) bool {
	leftPath, rightPath := joinPath(project, left), joinPath(project, right)
	if filepath.Clean(leftPath) == filepath.Clean(rightPath) {
		return true
	}
	leftParent, leftErr := store.CanonicalWithin(project, filepath.Dir(leftPath))
	rightParent, rightErr := store.CanonicalWithin(project, filepath.Dir(rightPath))
	if leftErr == nil && rightErr == nil && filepath.Join(leftParent, filepath.Base(leftPath)) == filepath.Join(rightParent, filepath.Base(rightPath)) {
		return true
	}
	leftInfo, leftErr := os.Stat(leftPath)
	rightInfo, rightErr := os.Stat(rightPath)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}
