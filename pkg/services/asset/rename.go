package asset

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
)

const indexName = "mind-index.yaml"

type replacement struct {
	Location
	Old string `json:"old"`
	New string `json:"new"`
}

type manualReview struct {
	Location
	Reason string `json:"reason"`
}

type RenamePlan struct {
	OldPath, NewPath string
	Replacements     []replacement
	ManualReview     []manualReview
	transaction      lifecycle.Plan
	articles         []string
	index            model.Index
	project          string
}

func (service Service) Rename(project, oldPath, newPath string, force bool) error {
	plan, err := PlanRename(context.Background(), project, project, oldPath, newPath, force)
	if err != nil {
		return err
	}
	return service.ApplyRename(context.Background(), plan)
}

func renameSelection(items []model.Asset, selector string) (int, error) {
	for _, match := range []func(model.Asset) bool{
		func(item model.Asset) bool { return item.Path == selector },
		func(item model.Asset) bool { return item.Name == selector },
	} {
		found := -1
		for i, item := range items {
			if match(item) {
				if found >= 0 {
					return -1, output.Usage("ambiguous asset selector: "+selector, "resolve duplicate entries and select the asset by its registered path")
				}
				found = i
			}
		}
		if found >= 0 {
			return found, nil
		}
	}
	return -1, notFound(selector)
}

func PlanRename(ctx context.Context, root, project, selector, target string, force bool) (RenamePlan, error) {
	result := RenamePlan{Replacements: []replacement{}, ManualReview: []manualReview{}}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if selector == "" || target == "" {
		return result, output.Usage("asset paths must not be empty", "")
	}
	if err := store.RejectTraversal(target, "project"); err != nil {
		return result, err
	}
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		return result, err
	}
	project, err = filepath.Abs(project)
	if err != nil {
		return result, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return result, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return result, err
	}
	if _, err := store.CanonicalWithin(root, project); err != nil {
		return result, err
	}
	result.project = project
	if err := CheckRenameRecovery(root); err != nil {
		return result, err
	}
	index, err := lifecycle.SnapshotFilesContext(ctx, project, []string{indexName})
	if err != nil {
		return result, err
	}
	document, err := store.DecodeIndex(index[indexName].Bytes, indexName, false)
	if err != nil {
		return result, err
	}
	items := assetEntries(document.Value)
	position, err := renameSelection(items, selector)
	if err != nil {
		return result, err
	}
	old, err := projectRelative(project, items[position].Path)
	if err != nil {
		return result, err
	}
	newPath, err := projectRelative(project, target)
	if err != nil {
		return result, err
	}
	result.OldPath, result.NewPath = old, newPath
	result.index = document.Value
	articles, err := articleFiles(ctx, project, document.Value)
	if err != nil {
		return result, err
	}
	result.articles = articles
	if old == indexName || old == "mind.yaml" || newPath == indexName || newPath == "mind.yaml" || slices.Contains(articles, newPath) || slices.Contains(articles, old) {
		return result, output.Usage("asset rename overlaps a project article or index", "choose a destination outside authored documents")
	}
	watches := append([]string{indexName, old, newPath}, articles...)
	var parents []string
	for parent := path.Dir(newPath); parent != "."; parent = path.Dir(parent) {
		info, err := os.Lstat(joinPath(project, parent))
		if errors.Is(err, os.ErrNotExist) {
			parents = append(parents, parent)
			continue
		}
		if err != nil {
			return result, err
		}
		if !info.IsDir() {
			return result, output.Usage("asset destination parent is not a directory: "+parent, "")
		}
		break
	}
	if len(parents) > 0 {
		watches = append(watches, parents[len(parents)-1])
	}
	slices.Sort(watches)
	watches = slices.Compact(watches)
	before, err := lifecycle.SnapshotFilesContext(ctx, project, watches)
	if err != nil {
		return result, err
	}
	if !slices.Equal(index[indexName].Bytes, before[indexName].Bytes) {
		return result, &output.Error{Kind: "stale_plan", Message: "asset index changed during rename planning", Lifecycle: true}
	}
	source, exists := before[old]
	if !exists {
		hint := "restore the registered file or reconcile with mf asset index"
		return result, &output.Error{Kind: "not_found", Message: "registered asset file missing: " + old, Hint: &hint}
	}
	if source.Kind != "file" {
		return result, output.Usage("asset source is not a regular file: "+old, "")
	}
	after := make(lifecycle.Snapshot, len(before)+len(parents)+1)
	for name, entry := range before {
		after[name] = entry
	}
	if old != newPath {
		if !force && slices.ContainsFunc(items, func(item model.Asset) bool {
			return path.Clean(item.Path) == newPath
		}) {
			return result, output.Usage("an asset at '"+newPath+"' already exists", "use --force to overwrite")
		}
		if err := result.relocate(ctx, before, after, parents, force); err != nil {
			return result, err
		}
		name := RenameName(newPath)
		var replaced []int
		for i, item := range items {
			if i == position {
				continue
			}
			if path.Clean(item.Path) == newPath {
				replaced = append(replaced, i)
			} else if item.Name == name {
				return result, output.Usage("duplicate asset name: "+name, "choose a unique destination name")
			}
		}
		raw, err := document.RenameAsset(position, name, newPath, replaced)
		if err != nil {
			return result, err
		}
		entry := before[indexName]
		entry.Bytes = raw
		after[indexName] = entry
	}
	prefix, err := filepath.Rel(root, project)
	if err != nil {
		return result, err
	}
	prefix = filepath.ToSlash(prefix)
	for i, watch := range watches {
		watches[i] = path.Join(prefix, watch)
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.transaction, err = lifecycle.NewPlan(root, "asset rename", watches, prefixSnapshot(prefix, before), prefixSnapshot(prefix, after))
	return result, errors.Join(err, ctx.Err())
}

func prefixSnapshot(prefix string, input lifecycle.Snapshot) lifecycle.Snapshot {
	result := make(lifecycle.Snapshot, len(input))
	for name, entry := range input {
		result[path.Join(prefix, name)] = entry
	}
	return result
}

func projectRelative(project, input string) (string, error) {
	full := joinPath(project, input)
	if _, err := store.CanonicalWithin(project, full); err != nil {
		return "", err
	}
	relative, err := filepath.Rel(project, full)
	if err == nil && relative == "." {
		err = output.Usage("asset path must name a file", "")
	}
	return filepath.ToSlash(relative), err
}

func (plan *RenamePlan) relocate(ctx context.Context, before, after lifecycle.Snapshot, parents []string, force bool) error {
	old, newPath := plan.OldPath, plan.NewPath
	if target, occupied := before[newPath]; occupied && (target.Kind != "file" || !force) {
		return fileExists(newPath)
	}
	for _, parent := range parents {
		after[parent] = lifecycle.Entry{Kind: "directory", Mode: 0755}
	}
	delete(after, old)
	after[newPath] = before[old]
	for _, article := range plan.articles {
		document, exists := before[article]
		if !exists || document.Kind != "file" {
			return &output.Error{Kind: "stale_plan", Message: "article changed during rename planning: " + article, Lifecycle: true}
		}
		source := string(document.Bytes)
		rewritten, err := plan.rewrite(ctx, source, article)
		if err != nil {
			return err
		}
		if rewritten != source {
			document.Bytes = []byte(rewritten)
			after[article] = document
		}
	}
	return nil
}

func (plan *RenamePlan) rewrite(ctx context.Context, source, article string) (string, error) {
	var updated strings.Builder
	cursor, scanned := 0, 0
	destinations, err := articleDestinations(ctx, source, article)
	if err != nil {
		return "", err
	}
	for _, link := range destinations {
		if err := plan.manualMentions(ctx, source, article, scanned, link.start); err != nil {
			return "", err
		}
		scanned = link.end
		if link.target != plan.OldPath {
			continue
		}
		old := source[link.start:link.end]
		raw, suffix := markdown.SplitLinkDestination([]byte(old))
		relative, err := filepath.Rel(filepath.FromSlash(path.Dir(article)), filepath.FromSlash(plan.NewPath))
		if err != nil {
			return "", err
		}
		newDestination := encodeDestination(raw, filepath.ToSlash(relative)) + suffix
		updated.WriteString(source[cursor:link.start])
		updated.WriteString(newDestination)
		cursor = link.end
		plan.Replacements = append(plan.Replacements, replacement{locationAt(source, article, link.start), old, newDestination})
	}
	if err := plan.manualMentions(ctx, source, article, scanned, len(source)); err != nil {
		return "", err
	}
	if cursor == 0 {
		return source, nil
	}
	updated.WriteString(source[cursor:])
	return updated.String(), nil
}

func encodeDestination(original, relative string) string {
	parts := strings.Split(relative, "/")
	originalParts := strings.Split(original, "/")
	if strings.HasPrefix(original, "./") && !strings.HasPrefix(relative, "../") {
		parts = append([]string{"."}, parts...)
	}
	encodedStyle := strings.Contains(original, "%")
	for i, part := range parts {
		// Retain spelling of unchanged components when their positions agree.
		if len(parts) == len(originalParts) {
			if decoded, err := url.PathUnescape(originalParts[i]); err == nil && decoded == part {
				parts[i] = originalParts[i]
				continue
			}
		}
		var encoded strings.Builder
		for _, b := range []byte(part) {
			if b <= ' ' || b == 127 || strings.ContainsRune("()#?%\"'<>:&\\", rune(b)) || encodedStyle && b >= 128 {
				fmt.Fprintf(&encoded, "%%%02X", b)
			} else {
				encoded.WriteByte(b)
			}
		}
		parts[i] = encoded.String()
	}
	return strings.Join(parts, "/")
}

func (plan *RenamePlan) manualMentions(ctx context.Context, source, article string, start, end int) error {
	name := path.Base(plan.OldPath)
	chunk := source[start:end]
	var offsets []int
	if strings.Contains(chunk, "%") {
		var decoded strings.Builder
		for i := 0; i < len(chunk); i++ {
			if i%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			offsets = append(offsets, i)
			if chunk[i] == '%' && i+2 < len(chunk) {
				if b, err := strconv.ParseUint(chunk[i+1:i+3], 16, 8); err == nil {
					decoded.WriteByte(byte(b))
					i += 2
					continue
				}
			}
			decoded.WriteByte(chunk[i])
		}
		chunk = decoded.String()
	}
	for cursor := 0; cursor < len(chunk); {
		if err := ctx.Err(); err != nil {
			return err
		}
		match := strings.Index(chunk[cursor:], name)
		if match < 0 {
			break
		}
		match += cursor
		cursor = match + len(name)
		before, _ := utf8.DecodeLastRuneInString(chunk[:match])
		after, _ := utf8.DecodeRuneInString(chunk[cursor:])
		if filenameRune(before) || filenameRune(after) {
			continue
		}
		if offsets != nil {
			match = offsets[match]
		}
		location := locationAt(source, article, start+match)
		plan.ManualReview = append(plan.ManualReview, manualReview{location, "possible asset mention outside a supported link destination"})
	}
	return ctx.Err()
}

func filenameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '-'
}

func (service Service) ApplyRename(ctx context.Context, plan RenamePlan) error {
	lock, err := store.AcquireWriteLock(plan.transaction.Root)
	if err != nil {
		return err
	}
	defer lock.Close()
	return service.ApplyRenameWithHeldLock(ctx, plan)
}

// ApplyRenameWithHeldLock uses the repository write lock held by the CLI session.
func (service Service) ApplyRenameWithHeldLock(ctx context.Context, plan RenamePlan) error {
	return service.applyRename(ctx, plan, lifecycle.Engine{})
}

func (service Service) applyRename(ctx context.Context, plan RenamePlan, engine lifecycle.Engine) error {
	root := plan.transaction.Root
	articles, err := articleFiles(ctx, plan.project, plan.index)
	if err != nil {
		return err
	}
	if !slices.Equal(articles, plan.articles) {
		return &output.Error{Kind: "stale_plan", Message: "article discovery changed during rename planning", Lifecycle: true}
	}
	engine.Context = ctx
	engine.AcquireLock = func(string) (io.Closer, error) { return io.NopCloser(strings.NewReader("")), nil }
	if err := CheckRenameRecovery(root); err != nil {
		return err
	}
	if err := engine.ValidatePlan(root, plan.transaction); err != nil {
		return err
	}
	if plan.OldPath == plan.NewPath {
		return nil
	}
	if service.WriteIndex != nil {
		engine.Filesystem = renameIndexWriter{Filesystem: lifecycle.OSFilesystem{}, project: plan.project, write: service.WriteIndex}
	}
	if err := engine.ApplyWithRollback(root, plan.transaction); err != nil {
		var failure *output.Error
		if errors.As(err, &failure) && failure.Kind == "recovery_required" {
			return renameRecoveryError(root, err)
		}
		return err
	}
	return nil
}

type renameIndexWriter struct {
	lifecycle.Filesystem
	project string
	write   func(string, []byte) error
}

func (writer renameIndexWriter) Rename(from, to string) error {
	if to != filepath.Join(writer.project, indexName) {
		return writer.Filesystem.Rename(from, to)
	}
	raw, err := writer.ReadFile(from)
	if err != nil {
		return err
	}
	if err := writer.write(to, raw); err != nil {
		return err
	}
	return writer.Remove(from)
}

func CheckRenameRecovery(root string) error {
	if err := (lifecycle.Engine{}).CheckRecovery(root); err != nil {
		return renameRecoveryError(root, err)
	}
	return nil
}

func renameRecoveryError(project string, cause error) error {
	hint := fmt.Sprintf("run mf lifecycle rollback --root %q or mf lifecycle resume --root %q", project, project)
	return &output.Error{Kind: "recovery_required", Message: cause.Error(), Hint: &hint, Lifecycle: true, Cause: cause}
}
