// Package deck parses the authored pages of an offline slide deck.
package deck

import (
	"context"
	"fmt"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/services/content"
)

// Location is an inclusive line range in the original source file.
type Location struct {
	Path               string
	StartLine, EndLine int
}

func (l Location) String() string {
	return fmt.Sprintf("%s:%d", l.Path, l.StartLine)
}

type BlockKind string

const (
	Markdown BlockKind = "markdown"
	HTML     BlockKind = "mf-html"
	CSS      BlockKind = "mf-css"
	Render   BlockKind = "mf-render"
)

type Block struct {
	Kind    BlockKind
	Source  Location
	Ordinal int
	Payload string
}

type PageMetadata struct {
	ID     string
	Title  string
	Source Location
}

type Page struct {
	PageMetadata
	Blocks []Block
}

type Selection struct {
	AllPages []PageMetadata
	Pages    []Page
}

// LoadPages resolves a registered Output and parses its authored sources.
func LoadPages(ctx context.Context, repo, project, selector, pageID string) (model.Output, Selection, error) {
	if err := ctx.Err(); err != nil {
		return model.Output{}, Selection{}, err
	}
	item, err := content.ResolveOutput(repo, project, selector)
	if err != nil {
		return model.Output{}, Selection{}, err
	}
	sources, err := content.ReadOutputSources(ctx, project, item)
	if err != nil {
		return model.Output{}, Selection{}, err
	}
	pages, err := parsePages(ctx, sources, pageID)
	return item, pages, err
}

// ParsePages parses ordered sources. An empty pageID selects every page.
// Page declarations and fence structure are validated before selection.
func ParsePages(sources []content.MarkdownSource, pageID string) (Selection, error) {
	return parsePages(context.Background(), sources, pageID)
}

type pageParser struct {
	pages []Page
	ids   map[string]Location
}

func parsePages(ctx context.Context, sources []content.MarkdownSource, pageID string) (Selection, error) {
	p := pageParser{ids: make(map[string]Location)}
	for i, source := range sources {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		if err := p.parseSource(source, i == 0); err != nil {
			return Selection{}, output.Usage(err.Error(), "")
		}
	}
	if len(p.pages) == 0 {
		return Selection{}, output.Usage("deck has no pages", "add a top-level mf-slide declaration")
	}
	result := Selection{AllPages: make([]PageMetadata, 0, len(p.pages))}
	for _, page := range p.pages {
		result.AllPages = append(result.AllPages, page.PageMetadata)
		if pageID == "" || page.ID == pageID {
			result.Pages = append(result.Pages, page)
		}
	}
	if len(result.Pages) == 0 {
		ids := make([]string, 0, len(result.AllPages))
		for _, page := range result.AllPages {
			ids = append(ids, page.ID)
		}
		return Selection{}, &output.Error{
			Kind: "not_found", Message: fmt.Sprintf("unknown page %q; valid pages: %s", pageID, strings.Join(ids, ", ")),
			Candidates: &ids,
		}
	}
	return result, nil
}

func (p *pageParser) parseSource(source content.MarkdownSource, first bool) error {
	visibility, err := markdown.BlockVisibility(source.Content)
	if err != nil {
		return fmt.Errorf("%s:1: %w", source.Path, err)
	}
	if visibility == "private" {
		if first {
			return fmt.Errorf("%s:1: the first source cannot be marked mind-forge-visibility: private", source.Path)
		}
		return nil
	}
	lines, offset := markdown.PublicFeedbackLines(source.Content)
	for i, line := range lines {
		lines[i] = strings.ReplaceAll(line, "\x00", "")
	}
	start := 0
	for _, fence := range deckFences(strings.Join(lines, "\n")) {
		if err := p.addMarkdown(lines, start, fence.start, source.Path, offset); err != nil {
			return err
		}
		location := Location{Path: source.Path, StartLine: offset + fence.start + 1, EndLine: offset + fence.end + 1}
		if err := p.addFence(fence, location); err != nil {
			return err
		}
		start = fence.end + 1
	}
	return p.addMarkdown(lines, start, len(lines), source.Path, offset)
}

func (p *pageParser) addMarkdown(lines []string, start, end int, path string, offset int) error {
	for start < end && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	if start == end {
		return nil
	}
	source := Location{Path: path, StartLine: offset + start + 1, EndLine: offset + end}
	return p.addBlock(Markdown, source, strings.Join(lines[start:end], "\n")+"\n")
}

func (p *pageParser) addFence(fence locatedFence, source Location) error {
	if fence.kind == slideFence {
		declaration := len(p.pages) + 1
		if !fence.closed {
			return fmt.Errorf("%s: page declaration %d: unclosed mf-slide fence", source, declaration)
		}
		id, title, err := parsePageHeader(fence.payload)
		if err != nil {
			return fmt.Errorf("%s: page declaration %d: %w", source, declaration, err)
		}
		if first, duplicate := p.ids[id]; duplicate {
			return fmt.Errorf("%s: duplicate page ID %q in page header; first declared at %s", source, id, first)
		}
		p.ids[id] = source
		p.pages = append(p.pages, Page{PageMetadata: PageMetadata{ID: id, Title: title, Source: source}})
		return nil
	}
	if len(p.pages) == 0 {
		return fmt.Errorf("%s: %s before the first page", source, fence.kind)
	}
	if !fence.closed {
		page := p.pages[len(p.pages)-1]
		return fmt.Errorf("%s: page %s, block %d (%s): unclosed %s fence", source, page.ID, len(page.Blocks)+1, fence.kind, fence.kind)
	}
	return p.addBlock(fence.kind, source, fence.payload)
}

func (p *pageParser) addBlock(kind BlockKind, source Location, payload string) error {
	if len(p.pages) == 0 {
		return fmt.Errorf("%s: %s before the first page", source, kind)
	}
	page := &p.pages[len(p.pages)-1]
	page.Blocks = append(page.Blocks, Block{Kind: kind, Source: source, Ordinal: len(page.Blocks) + 1, Payload: payload})
	return nil
}
