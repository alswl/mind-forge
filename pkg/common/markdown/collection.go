package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const CollectionMaxBytes = 256 << 10

type CollectionLink struct {
	Label, URL, Description string
}

var collectionMarker = regexp.MustCompile(`^(?:[-+*]|[0-9]{1,9}[.)]) +`)
var collectionExtraLink = regexp.MustCompile(`(?i)(?:https?://|\]\s*[([]|<[^>]+>)`)

func ParseCollection(raw []byte) ([]CollectionLink, error) {
	if len(raw) > CollectionMaxBytes || !utf8.Valid(raw) {
		return nil, errors.New("collection must be UTF-8 and no larger than 256 KiB")
	}
	parser := goldmark.New().Parser()
	var entries []CollectionLink
	var problems []error
	seen := map[string]int{}
	for i, line := range bytes.Split(raw, []byte("\n")) {
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		entry, err := parseCollectionLine(line, func(line []byte) ast.Node {
			return parser.Parse(text.NewReader(line))
		})
		if err != nil {
			problems = append(problems, fmt.Errorf("line %d: %w", i+1, err))
			continue
		}
		if prior, exists := seen[entry.URL]; exists {
			problems = append(problems, fmt.Errorf("duplicate destination on lines %d and %d", prior, i+1))
			continue
		}
		seen[entry.URL] = i + 1
		entries = append(entries, entry)
	}
	if len(entries) == 0 || len(entries) > 64 {
		problems = append(problems, errors.New("collection requires 1–64 entries"))
	}
	return entries, errors.Join(problems...)
}

func parseCollectionLine(line []byte, parse func([]byte) ast.Node) (CollectionLink, error) {
	var entry CollectionLink
	bad := errors.New("expected one inline Markdown link followed by a short description")
	if len(line) > 8<<10 || strings.IndexFunc(string(line), unicode.IsControl) >= 0 {
		return entry, bad
	}
	if marker := collectionMarker.FindIndex(line); marker != nil {
		line = line[marker[1]:]
	} else {
		trimmed := bytes.TrimLeft(line, " ")
		if len(line)-len(trimmed) > 3 {
			return entry, bad
		}
		line = trimmed
	}
	if !bytes.HasPrefix(line, []byte("[")) {
		return entry, bad
	}
	root := parse(line)
	paragraph, ok := root.FirstChild().(*ast.Paragraph)
	if !ok || paragraph.NextSibling() != nil {
		return entry, bad
	}
	link, ok := paragraph.FirstChild().(*ast.Link)
	if !ok || len(link.Title) != 0 {
		return entry, bad
	}
	entry.URL = string(decodeLinkDestination(link.Destination))
	u, err := url.Parse(entry.URL)
	if err != nil || u.Hostname() == "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") || len(entry.URL) > 4096 ||
		strings.IndexFunc(entry.URL, unicode.IsSpace) >= 0 || strings.IndexFunc(entry.URL, unicode.IsControl) >= 0 {
		return entry, errors.New("expected a valid HTTP(S) link without credentials")
	}
	err = ast.Walk(paragraph, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && node != link {
			switch node.(type) {
			case *ast.Link, *ast.AutoLink, *ast.Image, *ast.RawHTML:
				return ast.WalkStop, bad
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return entry, err
	}
	var label strings.Builder
	if err := ast.Walk(link, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch node := node.(type) {
			case *ast.Text:
				label.Write(decodeLinkDestination(node.Value(line)))
			case *ast.String:
				label.Write(node.Value)
			}
		}
		return ast.WalkContinue, nil
	}); err != nil {
		return entry, err
	}
	entry.Label = strings.TrimSpace(label.String())
	for i := range line {
		if i+2 >= len(line) || line[i] != ')' || line[i+1] != ' ' {
			continue
		}
		p, _ := parse(line[:i+1]).FirstChild().(*ast.Paragraph)
		if p == nil || p.ChildCount() != 1 {
			continue
		}
		l, ok := p.FirstChild().(*ast.Link)
		if ok && bytes.Equal(l.Destination, link.Destination) {
			entry.Description = strings.TrimSpace(string(line[i+2:]))
			break
		}
	}
	if entry.Label == "" || len(entry.Label) > 1024 || entry.Description == "" ||
		len(entry.Description) > 1024 || collectionExtraLink.MatchString(entry.Description) {
		return entry, bad
	}
	return entry, nil
}
