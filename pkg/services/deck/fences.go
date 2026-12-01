package deck

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const slideFence BlockKind = "mf-slide"

type locatedFence struct {
	kind       BlockKind
	start, end int
	closed     bool
	payload    string
}

// Goldmark keeps payload segments but omits the opening and closing lines.
type fenceLocator struct {
	parser.BlockParser
	locations map[ast.Node]locatedFence
}

func (p fenceLocator) Open(parent ast.Node, reader text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	node, state := p.BlockParser.Open(parent, reader, ctx)
	if fence, ok := node.(*ast.FencedCodeBlock); ok && fence.Info != nil && parent.Kind() == ast.KindDocument {
		kind := BlockKind(fence.Info.Value(reader.Source()))
		switch kind {
		case slideFence, HTML, CSS, Render:
			line, _ := reader.Position()
			p.locations[node] = locatedFence{kind: kind, start: line, end: line}
		}
	}
	return node, state
}

func (p fenceLocator) Continue(node ast.Node, reader text.Reader, ctx parser.Context) parser.State {
	line, _ := reader.Position()
	state := p.BlockParser.Continue(node, reader, ctx)
	if location, ok := p.locations[node]; ok {
		location.end = line
		location.closed = state&parser.Close != 0
		p.locations[node] = location
	}
	return state
}

func deckFences(body string) []locatedFence {
	source := []byte(body)
	locator := fenceLocator{BlockParser: parser.NewFencedCodeBlockParser(), locations: make(map[ast.Node]locatedFence)}
	parsers := parser.DefaultBlockParsers()
	for i, entry := range parsers {
		if entry.Value == locator.BlockParser {
			parsers[i] = util.Prioritized(locator, entry.Priority)
			break
		}
	}
	markdownParser := parser.NewParser(
		parser.WithBlockParsers(parsers...),
		parser.WithParagraphTransformers(util.Prioritized(extension.NewTableParagraphTransformer(), 200)),
	)
	doc := markdownParser.Parse(text.NewReader(source))
	var fences []locatedFence
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		if location, ok := locator.locations[node]; ok {
			location.payload = string(node.Lines().Value(source))
			fences = append(fences, location)
		}
	}
	return fences
}

var pageIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func parsePageHeader(payload string) (id, title string, err error) {
	decoder := json.NewDecoder(strings.NewReader(payload))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return "", "", fmt.Errorf("expected one JSON object with id and title")
	}
	fields := make(map[string]string, 2)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return "", "", fmt.Errorf("invalid page header: %w", err)
		}
		name, ok := token.(string)
		if !ok || (name != "id" && name != "title") {
			return "", "", fmt.Errorf("unknown page field %q", token)
		}
		if _, exists := fields[name]; exists {
			return "", "", fmt.Errorf("duplicate page field %q", name)
		}
		var value *string
		if err := decoder.Decode(&value); err != nil || value == nil {
			return "", "", fmt.Errorf("page field %q must be a string", name)
		}
		fields[name] = *value
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return "", "", fmt.Errorf("expected one JSON object with id and title")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return "", "", fmt.Errorf("expected one JSON object with id and title")
	}
	id, title = fields["id"], fields["title"]
	if !pageIDPattern.MatchString(id) {
		return "", "", fmt.Errorf("invalid page ID %q; expected [a-z][a-z0-9-]*", id)
	}
	if strings.TrimSpace(title) == "" {
		return "", "", fmt.Errorf("page requires a non-empty title")
	}
	return id, title, nil
}
