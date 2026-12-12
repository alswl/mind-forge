package lifecycle

import (
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
)

type LinkChange struct {
	Old, New string
}

var markdownPathEscapes = strings.NewReplacer("&", "%26", "\\", "%5C", ":", "%3A")

// RewriteInboundMarkdown rewrites only parsed Markdown destinations whose
// repository paths appear in targets. The caller supplies their final paths.
func RewriteInboundMarkdown(source, origin, newOrigin string, targets map[string]string) (string, []LinkChange, error) {
	body, ranges := markdown.LinkDestinations(source, true)
	starts := make([]int, 0, len(ranges))
	for start := range ranges {
		starts = append(starts, start)
	}
	slices.Sort(starts)
	var rewritten strings.Builder
	cursor := 0
	changes := []LinkChange{}
	for _, start := range starts {
		destination := ranges[start].Raw
		target, matched := targets[markdown.RelativeLinkTarget(destination, origin)]
		if !matched {
			continue
		}
		old := string(destination)
		raw, suffix := markdown.SplitLinkDestination(destination)
		relative, err := rebaseReference(newOrigin, target, raw, "")
		replacement := markdownPathEscapes.Replace(relative) + suffix
		if err != nil {
			return "", nil, referenceError("reference_unsupported", origin, start, "cannot rebase destination")
		}
		if replacement == old {
			continue
		}
		rewritten.WriteString(body[cursor:start])
		rewritten.WriteString(replacement)
		cursor = start + len(old)
		changes = append(changes, LinkChange{Old: old, New: replacement})
	}
	if len(changes) == 0 {
		return source, changes, nil
	}
	return source[:len(source)-len(body)] + rewritten.String() + body[cursor:], changes, nil
}

// HasInboundMarkdownLink checks parsed Markdown link destinations against local paths.
func HasInboundMarkdownLink(source, origin string, targets map[string]bool) bool {
	_, destinations := markdown.LinkDestinations(source, true)
	for _, destination := range destinations {
		if targets[markdown.RelativeLinkTarget(destination.Raw, origin)] {
			return true
		}
	}
	return false
}
