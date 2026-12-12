package content

import (
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/managers/lifecycle"
)

func articleReferenceConflict(target string) error {
	hint := "choose an unused destination or move the existing file first"
	return &output.Error{Kind: "file_exists", Message: "article relocation destination is already occupied: " + target, Hint: &hint}
}

func (inventory *contentInventory) finishArticleReferences(operation string, result output.VerbResult, source, target string, relocations map[string]string) (ContentMutation, error) {
	changes := []output.ReferenceChange{}
	if source != target {
		targets := map[string]string{}
		for name := range inventory.before {
			if name == source || strings.HasPrefix(name, source+"/") {
				targets[name] = target + strings.TrimPrefix(name, source)
			}
		}
		finalPaths := maps.Clone(targets)
		for to, from := range relocations {
			finalPaths[from] = to
		}
		for _, name := range slices.Sorted(maps.Keys(inventory.before)) {
			if !strings.EqualFold(path.Ext(name), ".md") {
				continue
			}
			final := name
			if to, moved := finalPaths[name]; moved {
				final = to
			}
			entry := inventory.after[final]
			if entry.Kind != "file" || !utf8.Valid(entry.Bytes) {
				continue
			}
			updated, links, err := lifecycle.RewriteInboundMarkdown(string(entry.Bytes), name, final, targets)
			if err != nil {
				return ContentMutation{}, err
			}
			if len(links) > 0 {
				entry.Bytes = []byte(updated)
				inventory.after[final] = entry
				for _, link := range links {
					changes = append(changes, output.ReferenceChange{File: final, Old: link.Old, New: link.New})
				}
			}
		}
	}
	mutation, err := inventory.finish(operation, result)
	if err != nil {
		return ContentMutation{}, err
	}
	preview, err := mutation.Plan.Preview()
	if err != nil {
		return ContentMutation{}, err
	}
	files := []string{}
	for _, write := range preview {
		if inventory.before[write.Path].Kind == "file" || inventory.after[write.Path].Kind == "file" {
			files = append(files, write.Path)
		}
	}
	mutation.Result.Details["changed_files"] = files
	mutation.Result.Details["reference_changes"] = changes
	return mutation, nil
}
