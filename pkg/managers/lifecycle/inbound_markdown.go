package lifecycle

import (
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type LinkChange struct {
	Old, New string
}

var markdownPathEscapes = strings.NewReplacer("&", "%26", "\\", "%5C", ":", "%3A")

// RewriteInboundMarkdown rewrites only parsed Markdown destinations whose
// repository paths appear in targets. The caller supplies their final paths.
func RewriteInboundMarkdown(source, origin, newOrigin string, targets map[string]string) (string, []LinkChange, error) {
	body, ranges := inboundMarkdownDestinations(source)
	starts := make([]int, 0, len(ranges))
	for start := range ranges {
		starts = append(starts, start)
	}
	slices.Sort(starts)
	var rewritten strings.Builder
	cursor := 0
	changes := []LinkChange{}
	for _, start := range starts {
		destination := ranges[start]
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
	_, destinations := inboundMarkdownDestinations(source)
	for _, destination := range destinations {
		if targets[markdown.RelativeLinkTarget(destination, origin)] {
			return true
		}
	}
	return false
}

func inboundMarkdownDestinations(source string) (string, map[int][]byte) {
	_, body, _, _ := markdown.InitialFrontMatter(source)
	data := []byte(body)
	context := parser.NewContext()
	document := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(data), parser.WithContext(context))
	ranges := map[int][]byte{}
	collect := func(destination []byte) {
		if len(destination) == 0 {
			return
		}
		// Goldmark returns a slice of the source for link destinations. Check
		// the backing address before using the offset to patch author bytes.
		start := cap(data) - cap(destination)
		if start >= 0 && start < len(data) && &data[start] == &destination[0] {
			ranges[start] = destination
		}
	}
	for _, reference := range context.References() {
		collect(reference.Destination())
	}
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch link := node.(type) {
			case *ast.Link:
				collect(link.Destination)
			case *ast.Image:
				collect(link.Destination)
			}
		}
		return ast.WalkContinue, nil
	})
	return body, ranges
}
