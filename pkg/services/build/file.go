package build

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type FileBuild struct {
	Source string
	Output string
}

func NewFileBuild(cwd, source string, destination *string) (FileBuild, error) {
	if source == "" || (destination != nil && *destination == "") {
		return FileBuild{}, output.Usage("input and output paths must not be empty", "")
	}
	resolve := func(path string) string {
		if filepath.IsAbs(path) {
			return filepath.Clean(path)
		}
		return filepath.Join(cwd, path)
	}
	source = resolve(source)
	target := strings.TrimSuffix(source, filepath.Ext(source)) + ".html"
	if destination != nil {
		target = resolve(*destination)
	}
	build := FileBuild{Source: source, Output: target}
	if source == target {
		return FileBuild{}, build.overlap()
	}
	return build, nil
}

type FileArtifact struct {
	Size    int
	Warning string
}

func (build FileBuild) Execute(ctx context.Context) (FileArtifact, error) {
	artifact, err := build.execute(ctx)
	if err == nil {
		return artifact, nil
	}
	var failure *output.Error
	if errors.As(err, &failure) {
		return FileArtifact{}, err
	}
	return FileArtifact{}, &output.Error{Kind: "build_file_failed", Message: fmt.Sprintf("build %q: %v", build.Source, err), Cause: err}
}

func (build FileBuild) execute(ctx context.Context) (FileArtifact, error) {
	if err := ctx.Err(); err != nil {
		return FileArtifact{}, err
	}
	source, err := os.Stat(build.Source)
	if err != nil {
		return FileArtifact{}, err
	}
	if !source.Mode().IsRegular() {
		return FileArtifact{}, errors.New("input must be a regular file")
	}
	if err := build.checkOutput(source); err != nil {
		return FileArtifact{}, err
	}
	outputDir := filepath.Dir(build.Output)
	rebase := fileReferences{from: filepath.Dir(build.Source), to: outputDir}
	html, err := build.renderFile(false, rebase)
	if err != nil {
		return FileArtifact{}, err
	}
	if err := ctx.Err(); err != nil {
		return FileArtifact{}, err
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return FileArtifact{}, fmt.Errorf("create output directory: %w", err)
	}
	filesystem := &fileBuildPublication{ctx: ctx, build: build, source: source}
	err = (store.AtomicWriter{Filesystem: filesystem}).Write(build.Output, []byte(html), 0644)
	if err != nil && !filesystem.published {
		return FileArtifact{}, fmt.Errorf("publish %q: %w", build.Output, err)
	}
	artifact := FileArtifact{Size: len(html)}
	if err != nil {
		artifact.Warning = fmt.Sprintf("build %q: published %q but could not finish syncing or cleaning up: %v", build.Source, build.Output, err)
	}
	return artifact, nil
}

func (build FileBuild) renderFile(includePrivate bool, transformer parser.ASTTransformer) (string, error) {
	body, err := readText(build.Source)
	if err != nil {
		return "", err
	}
	template := DefaultHTMLTemplate
	if includePrivate {
		template = `<p class="mf-content" aria-live="polite"><strong>Private Content review mode</strong></p>` + template
	} else {
		body, _ = markdown.StripPrivateCallouts(body)
	}
	title := strings.TrimSuffix(filepath.Base(build.Source), filepath.Ext(build.Source))
	return renderHTML(body, title, template, goldmark.WithParserOptions(
		parser.WithASTTransformers(util.Prioritized(transformer, 100)),
	))
}

func (build FileBuild) overlap() error {
	return output.Usage(fmt.Sprintf("output %q overlaps input %q", build.Output, build.Source), "choose a different path with --out")
}

func (build FileBuild) checkOutput(source os.FileInfo) error {
	destination, err := os.Stat(build.Output)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if os.SameFile(source, destination) {
		return build.overlap()
	}
	return nil
}

type fileBuildPublication struct {
	store.OSFilesystem
	ctx       context.Context
	build     FileBuild
	source    os.FileInfo
	published bool
}

func (p *fileBuildPublication) Rename(from, to string) error {
	if err := p.ctx.Err(); err != nil {
		return err
	}
	current, err := os.Stat(p.build.Source)
	if err != nil {
		return err
	}
	if !os.SameFile(p.source, current) {
		return errors.New("source was replaced during the build")
	}
	if err := p.build.checkOutput(current); err != nil {
		return err
	}
	err = p.OSFilesystem.Rename(from, to)
	p.published = err == nil
	return err
}

type fileReferences struct{ from, to string }

func (rebase fileReferences) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	if rebase.from == rebase.to {
		return
	}
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var destination *[]byte
		switch node := node.(type) {
		case *ast.Link:
			destination = &node.Destination
		case *ast.Image:
			destination = &node.Destination
		}
		if destination != nil {
			if target, ok := markdown.RebaseLocalReference(string(*destination), rebase.from, rebase.to); ok {
				*destination = []byte(target)
			}
		}
		return ast.WalkContinue, nil
	})
}
