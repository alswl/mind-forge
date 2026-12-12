package content

import (
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type articleDriftLink struct {
	path string
	line int
}

// positionedLinks delegates parsing to Goldmark. The parser still has the
// source offset of the closing label, including for empty or reference labels.
type positionedLinks struct {
	parser.InlineParser
	offsets map[*ast.Link]int
}

func (p positionedLinks) Parse(parent ast.Node, reader text.Reader, ctx parser.Context) ast.Node {
	_, segment := reader.PeekLine()
	node := p.InlineParser.Parse(parent, reader, ctx)
	if link, ok := node.(*ast.Link); ok {
		p.offsets[link] = segment.Start
	}
	return node
}

func articleDriftLinks(source, origin string) []articleDriftLink {
	_, body, _, _ := markdown.InitialFrontMatter(source)
	firstLine := 1 + strings.Count(source[:len(source)-len(body)], "\n")
	data := []byte(body)
	lineStarts := []int{0}
	for i, b := range data {
		if b == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	positions := positionedLinks{InlineParser: parser.NewLinkParser(), offsets: map[*ast.Link]int{}}
	inlines := parser.DefaultInlineParsers()
	for i, inline := range inlines {
		if inline.Value == positions.InlineParser {
			inlines[i] = util.Prioritized(positions, inline.Priority)
		}
	}
	p := parser.NewParser(parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithInlineParsers(inlines...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))
	doc := goldmark.New(goldmark.WithParser(p), goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(data))
	links := []articleDriftLink{}
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		link, ok := node.(*ast.Link)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		offset, located := positions.offsets[link]
		if !located {
			return ast.WalkContinue, nil
		}
		destination := util.ResolveNumericReferences(util.ResolveEntityNames(util.UnescapePunctuations(link.Destination)))
		if target := articleDriftTarget(string(destination), origin); target != "" {
			line := firstLine + sort.SearchInts(lineStarts, offset+1) - 1
			links = append(links, articleDriftLink{path: target, line: line})
		}
		return ast.WalkContinue, nil
	})
	return links
}

func articleDriftTarget(destination, origin string) string {
	target, err := url.Parse(destination)
	if err != nil || target.Scheme != "" || target.Host != "" || target.Path == "" || strings.HasPrefix(target.Path, "/") {
		return ""
	}
	return path.Join(path.Dir(origin), target.Path)
}
