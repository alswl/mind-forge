package markdown

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// LocalImageTargets returns used Markdown image destinations in document order.
// Goldmark resolves reference-style images while ignoring unused definitions,
// literal code and raw HTML images.
func LocalImageTargets(body, origin string) []string {
	if _, publicBody, _, ok := InitialFrontMatter(body); ok {
		body = publicBody
	}
	body, _ = StripPrivateCallouts(body)
	body = StripFeedbackComments(body)
	root := goldmark.New().Parser().Parse(text.NewReader([]byte(body)))
	var targets []string
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if image, ok := node.(*ast.Image); ok && entering {
			if target := RelativeLinkTarget(image.Destination, origin); target != "" {
				targets = append(targets, target)
			}
		}
		return ast.WalkContinue, nil
	})
	return targets
}
