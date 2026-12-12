package markdown

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type LinkSpan struct {
	Raw   []byte
	Image bool
}

// LinkDestinations returns the Markdown body and source spans of parsed destinations.
func LinkDestinations(source string, includeUnusedDefinitions bool) (string, map[int]LinkSpan) {
	_, body, _, _ := InitialFrontMatter(source)
	data := []byte(body)
	context := parser.NewContext()
	document := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(data), parser.WithContext(context))
	ranges := map[int]LinkSpan{}
	collect := func(destination []byte, image bool) {
		if len(destination) == 0 {
			return
		}
		// Goldmark returns a slice of the source for link destinations. Check
		// the backing address before using the offset to patch author bytes.
		start := cap(data) - cap(destination)
		if start >= 0 && start < len(data) && &data[start] == &destination[0] {
			ranges[start] = LinkSpan{Raw: destination, Image: image || ranges[start].Image}
		}
	}
	if includeUnusedDefinitions {
		for _, reference := range context.References() {
			collect(reference.Destination(), false)
		}
	}
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch link := node.(type) {
			case *ast.Link:
				collect(link.Destination, false)
			case *ast.Image:
				collect(link.Destination, true)
			}
		}
		return ast.WalkContinue, nil
	})
	return body, ranges
}
