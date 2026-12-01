package build

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"html/template"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	nethtml "golang.org/x/net/html"
)

//go:embed assets/html.js
var htmlRuntime string

//go:embed assets/html.css
var htmlStyle string

const DefaultHTMLTemplate = `<main class="mf-content">{{content}}</main>`

func cleanHTML(value string) string {
	p := bluemonday.UGCPolicy()
	p.AllowNoAttrs().OnElements("main", "figure", "figcaption", "details", "summary")
	p.AllowAttrs("class", "aria-live").Globally()
	p.AllowAttrs("open").OnElements("details")
	p.RequireNoFollowOnLinks(false)
	p.RequireNoReferrerOnLinks(true)
	return p.Sanitize(value)
}

func PrepareHTMLTemplate(value string) (string, error) {
	value = cleanHTML(value)
	doc, err := nethtml.Parse(strings.NewReader(value))
	if err != nil {
		return "", err
	}
	standalone := 0
	var visit func(*nethtml.Node)
	visit = func(n *nethtml.Node) {
		if n.Type == nethtml.TextNode && strings.TrimSpace(n.Data) == "{{content}}" {
			standalone++
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)
	if strings.Count(value, "{{content}}") != 1 || standalone != 1 {
		return "", fmt.Errorf("HTML body template must contain exactly one standalone {{content}} text placeholder after safety filtering")
	}
	return value, nil
}

// RenderHTML consumes assembled public Markdown. The renderer alone owns the
// executable runtime and head; source HTML is displayed as escaped text.
func RenderHTML(source, title, template string) (string, error) {
	return renderHTML(source, title, template)
}

func renderHTML(source, title, template string, options ...goldmark.Option) (string, error) {
	rendered, err := renderMarkdown(source, options...)
	if err != nil {
		return "", err
	}
	escapedTitle := html.EscapeString(title)
	before, after, ok := strings.Cut(template, "{{content}}")
	if !ok {
		return "", fmt.Errorf("HTML body template is missing {{content}}")
	}
	before = strings.ReplaceAll(before, "{{title}}", escapedTitle)
	after = strings.ReplaceAll(after, "{{title}}", escapedTitle)
	bodyHTML := cleanHTML(before + rendered + after)
	return htmlDocument(title, bodyHTML, "", "'none'"), nil
}

func renderMarkdown(source string, options ...goldmark.Option) (string, error) {
	md := htmlMarkdown(options...)
	var output bytes.Buffer
	if err := md.Convert([]byte(markdownBody(source)), &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

// RenderStaticMarkdown renders a fragment with literal HTML and plain code.
func RenderStaticMarkdown(source string) (string, error) {
	md := htmlMarkdown(goldmark.WithRendererOptions(renderer.WithNodeRenderers(
		util.Prioritized(staticFragmentRenderer{}, 90),
	)))
	var output bytes.Buffer
	err := md.Convert([]byte(source), &output)
	return output.String(), err
}

func htmlDocument(title, body, extraStyle, formAction string) string {
	hash := sha256.Sum256([]byte(htmlRuntime))
	return fmt.Sprintf("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; script-src 'sha256-%s' https://cdn.jsdelivr.net/npm/mermaid@11.12.0/; style-src 'unsafe-inline'; img-src 'self' https: http:; font-src 'self'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action %s\"><title>%s</title><style>%s</style></head><body>%s<script type=\"module\">%s</script></body></html>\n", base64.StdEncoding.EncodeToString(hash[:]), formAction, html.EscapeString(title), htmlStyle+extraStyle, body, htmlRuntime)
}

// RenderBrowserDocument wraps a trusted UI template in the existing reader.
func RenderBrowserDocument(title string, body template.HTML, style template.CSS) string {
	return htmlDocument(title, string(body), string(style), "'self'")
}

func markdownBody(source string) string {
	_, body, eol, ok := markdown.InitialFrontMatter(source)
	if ok {
		return strings.TrimPrefix(body, eol)
	}
	return source
}

func htmlMarkdown(options ...goldmark.Option) goldmark.Markdown {
	defaults := []goldmark.Option{
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(safeHTMLRenderer{}, 100))),
	}
	return goldmark.New(append(defaults, options...)...)
}

// RenderHTMLBlocks parses the full snapshot so reference definitions and block
// nesting have the same meaning as in the static build.
func RenderHTMLBlocks(source string, rewrite func(string) string) ([]string, error) {
	raw := []byte(markdownBody(source))
	md := htmlMarkdown()
	doc := md.Parser().Parse(text.NewReader(raw))
	rewriteHTMLReferences(doc, rewrite)
	blocks := make([]string, 0, doc.ChildCount())
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		var output bytes.Buffer
		if err := md.Renderer().Render(&output, raw, node); err != nil {
			return nil, err
		}
		if rendered := cleanHTML(output.String()); strings.TrimSpace(rendered) != "" {
			blocks = append(blocks, rendered)
		}
	}
	return blocks, nil
}

type htmlReferenceTransformer func(string) string

func (rewrite htmlReferenceTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	rewriteHTMLReferences(doc, rewrite)
}

func rewriteHTMLReferences(doc ast.Node, rewrite func(string) string) {
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch node := node.(type) {
			case *ast.Link:
				node.Destination = []byte(rewrite(string(node.Destination)))
			case *ast.Image:
				node.Destination = []byte(rewrite(string(node.Destination)))
			}
		}
		return ast.WalkContinue, nil
	})
}

func RenderPreviewHTML(source, title string, rewrite func(string) string) (string, error) {
	return renderHTML(source, title, DefaultHTMLTemplate, goldmark.WithParserOptions(
		parser.WithASTTransformers(util.Prioritized(htmlReferenceTransformer(rewrite), 100)),
	))
}

// RenderPreviewBody returns Markdown filtered by the static renderer's policy.
func RenderPreviewBody(source string, rewrite func(string) string) (template.HTML, error) {
	raw, err := renderMarkdown(source, goldmark.WithParserOptions(
		parser.WithASTTransformers(util.Prioritized(htmlReferenceTransformer(rewrite), 100)),
	))
	if err != nil {
		return "", err
	}
	return template.HTML(cleanHTML(raw)), nil
}

type safeHTMLRenderer struct{}

type staticFragmentRenderer struct{}

func (staticFragmentRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderPlainCode)
}

func (safeHTMLRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindRawHTML, renderLiteralHTML)
	reg.Register(ast.KindHTMLBlock, renderLiteralHTML)
	reg.Register(ast.KindFencedCodeBlock, renderCode)
}

func renderLiteralHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	var value []byte
	switch n := node.(type) {
	case *ast.RawHTML:
		value = n.Segments.Value(source)
	case *ast.HTMLBlock:
		value = n.Lines().Value(source)
		if n.HasClosure() {
			value = append(value, n.ClosureLine.Value(source)...)
		}
	}
	_, err := w.WriteString(html.EscapeString(string(value)))
	return ast.WalkSkipChildren, err
}

func renderCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	info := ""
	if n.Info != nil {
		info = strings.TrimSpace(string(n.Info.Segment.Value(source)))
	}
	if info == "mermaid" {
		value := html.EscapeString(string(n.Lines().Value(source)))
		_, err := w.WriteString("<figure class=\"mf-diagram\"><p class=\"mf-diagram-status\" aria-live=\"polite\">Mermaid diagram is not rendered yet. JavaScript and CDN access are required; source follows.</p><div class=\"mf-diagram-output\"></div><details open><summary>Diagram source</summary><pre><code>" + value + "</code></pre></details></figure>\n")
		return ast.WalkSkipChildren, err
	}
	return renderPlainCode(w, source, node, entering)
}

func renderPlainCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	value := html.EscapeString(string(n.Lines().Value(source)))
	class := ""
	if language := n.Language(source); len(language) > 0 {
		class = " class=\"language-" + html.EscapeString(string(language)) + "\""
	}
	_, err := w.WriteString("<pre><code" + class + ">" + value + "</code></pre>\n")
	return ast.WalkSkipChildren, err
}
