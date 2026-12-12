package source

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
)

var collectionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func (service Service) addCollection(ctx context.Context, root, project, cwd, input string, options AddOptions) (AddOutcome, error) {
	if options.Name == nil || !collectionName.MatchString(*options.Name) ||
		options.Force || options.RegisterOnly || options.Link || options.Kind != nil || options.SourceKind != nil ||
		ClassifyInput(input) == URLInput {
		return AddOutcome{}, output.Usage("--collection requires a local Markdown file and a valid --name", "omit --force, --link, --register-only, --file-kind and --source-kind")
	}
	layout, err := projectLayout(project)
	if err != nil {
		return AddOutcome{}, err
	}
	inputPath, err := ResolveInput(input, project, filepath.Join(project, layout.Sources), cwd, root)
	if err != nil {
		return AddOutcome{}, err
	}
	raw, err := store.ReadCollectionInput(inputPath)
	if err != nil {
		return AddOutcome{}, err
	}
	rows, err := markdown.ParseCollection(raw)
	if err != nil {
		return AddOutcome{}, output.Usage(err.Error(), "use one labeled Markdown link and description per line")
	}
	name := *options.Name
	if _, err := recoverLocalCollection(ctx, project, layout.Sources, name, "register", "", options.DryRun); err != nil {
		return AddOutcome{}, err
	}
	doc, err := readIndex(project)
	if err != nil {
		return AddOutcome{}, err
	}
	prefix := filepath.ToSlash(filepath.Join(layout.Sources, store.CollectionDirectory)) + "/"
	relative := prefix + name + "/" + store.CollectionDescriptor
	destination, err := store.CollectionPath(project, relative)
	if err != nil {
		return AddOutcome{}, err
	}
	for _, item := range sourceEntries(doc.Value) {
		if item.Collection == nil && item.Path != nil && strings.HasPrefix(*item.Path, prefix) {
			return AddOutcome{}, output.Usage("reserved collection directory contains a legacy registration", "")
		}
		if item.Name != name {
			continue
		}
		if item.Collection != nil && len(item.Collection.Entries) == len(rows) {
			if err := store.ValidateCollection(project, layout.Sources, item); err != nil {
				return AddOutcome{}, err
			}
			same := true
			for i, row := range rows {
				entry := item.Collection.Entries[i]
				same = same && entry.Label == row.Label && entry.URL == row.URL && entry.Description == row.Description
			}
			if same {
				return AddOutcome{Source: item, Mode: "collection"}, nil
			}
		}
		return AddOutcome{}, NameCollisionError(name, nil)
	}
	if _, err := os.Lstat(filepath.Dir(destination)); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return AddOutcome{}, err
		}
		return AddOutcome{}, output.Usage("collection destination already exists", "choose a unique --name")
	}
	result, updated, err := service.prepareAdd(doc.Value, name, "file", nil, nil, &relative, false, nil)
	if err != nil {
		return AddOutcome{}, err
	}
	collection := &model.SourceCollection{Version: 1, DescriptorSHA256: store.CollectionDigest(raw)}
	for _, row := range rows {
		collection.Entries = append(collection.Entries, model.SourceCollectionEntry{
			Kind: "external", Label: row.Label, URL: row.URL, Description: row.Description,
			Verification: model.SourceCollectionVerification{Status: "unverified"},
		})
	}
	for i := range *updated.Sources {
		if (*updated.Sources)[i].Name == name {
			(*updated.Sources)[i].Collection = collection
		}
	}
	result.Source.Collection, result.Mode, result.Changed = collection, "collection", true
	if options.DryRun {
		return result, nil
	}
	err = service.applyLocalCollection(ctx, project, layout.Sources, lifecycle.CollectionChange{Operation: "register", Name: name}, doc, updated, raw)
	return result, err
}

func (service Service) saveCollection(project string, document *store.IndexDocument, updated model.Index) (bool, error) {
	return store.CommitUnchangedIndex(filepath.Join(project, "mind-index.yaml"), document, func() ([]byte, error) { return document.Render(updated) }, service.WriteIndex)
}

func (service Service) applyLocalCollection(ctx context.Context, project, sources string, change lifecycle.CollectionChange, doc *store.IndexDocument, updated model.Index, descriptor []byte) error {
	var err error
	change.Before, change.After, err = doc.CollectionIndexDigests(func() ([]byte, error) { return doc.Render(updated) })
	if err != nil {
		return err
	}
	return lifecycle.ApplyCollectionChange(ctx, project, sources, change, descriptor, func() (bool, error) {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return service.saveCollection(project, doc, updated)
	}, service.collectionCheckpoint)
}

func recoverLocalCollection(ctx context.Context, project, sources, selector, operation, newName string, dryRun bool) (bool, error) {
	if dryRun {
		return false, ctx.Err()
	}
	name := selector
	if filepath.Base(selector) == store.CollectionDescriptor {
		name = filepath.Base(filepath.Dir(selector))
		if selector != collectionLocation(sources, name) {
			return false, nil
		}
	}
	if !collectionName.MatchString(name) {
		return false, nil
	}
	return lifecycle.RecoverCollectionChange(ctx, project, sources, name, operation, newName)
}
