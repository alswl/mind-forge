package build

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	files "github.com/alswl/mind-forge/pkg/dal/preview"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/util"
	nethtml "golang.org/x/net/html"
)

type OutputPreview struct {
	HTML      string
	resources map[string]string
}

// Resource returns the captured bytes as a read-only string.
func (page *OutputPreview) Resource(id string) (string, bool) {
	data, ok := page.resources[id]
	return data, ok
}

func (source OutputPreviewSource) Preview(ctx context.Context, generation uint64) (*OutputPreview, error) {
	inputs, err := source.readInputs(ctx, true)
	if err != nil {
		return nil, err
	}
	return inputs.render(ctx, generation, source.streams)
}

func (inputs *outputInputs) render(ctx context.Context, generation uint64, streams ProcessIO) (*OutputPreview, error) {
	var staged *os.Root
	if len(inputs.rules) > 0 && len(inputs.assets) > 0 {
		dir, err := os.MkdirTemp("", "mf-output-preview-")
		if err != nil {
			return nil, previewProblem("Cannot create the preview staging directory", "", err)
		}
		defer os.RemoveAll(dir)
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, previewProblem("Cannot resolve the preview staging directory", "", err)
		}
		if err := inputs.stage(ctx, dir, streams); err != nil {
			return nil, err
		}
		staged, err = os.OpenRoot(dir)
		if err != nil {
			return nil, previewProblem("Cannot open the staged resources", "", err)
		}
		defer staged.Close()
	}

	page := &OutputPreview{resources: make(map[string]string)}
	var referenceError error
	rewrite := func(target string) string {
		ref, path := inputs.localReference(target)
		if ref == nil {
			return target
		}
		if path == "" {
			return "#"
		}
		id := fmt.Sprintf("%x/%s", sha256.Sum256([]byte(path)), filepath.Base(path))
		if _, ok := page.resources[id]; !ok {
			data, err := inputs.resource(staged, path)
			if err != nil {
				if referenceError == nil {
					referenceError = previewProblem("Cannot read a referenced resource", path, err)
				}
				return "#"
			}
			page.resources[id] = string(data)
		}
		ref.Path, ref.RawPath = "resources/"+strconv.FormatUint(generation, 10)+"/"+id, ""
		ref.RawPath = strings.ReplaceAll(ref.EscapedPath(), "&", "%26")
		return ref.String()
	}
	template := rewriteTemplateImages(inputs.template, rewrite)
	html, err := renderHTML(inputs.body, inputs.title, template,
		goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(htmlReferenceTransformer(rewrite), 100))))
	if err != nil {
		return nil, previewProblem("Cannot render the Output HTML", "", err)
	}
	if referenceError != nil {
		return nil, referenceError
	}
	page.HTML = html
	return page, ctx.Err()
}

// PrepareHTMLTemplate has already sanitized the template. Only image sources
// that survive that policy participate in resolution against the build path.
func rewriteTemplateImages(template string, rewrite func(string) string) string {
	tokenizer := nethtml.NewTokenizer(strings.NewReader(template))
	var result strings.Builder
	offset := 0
	for kind := tokenizer.Next(); kind != nethtml.ErrorToken; kind = tokenizer.Next() {
		end := offset + len(tokenizer.Raw())
		raw := template[offset:end]
		offset = end
		if kind == nethtml.StartTagToken || kind == nethtml.SelfClosingTagToken {
			token := tokenizer.Token()
			if token.Data == "img" {
				for i := range token.Attr {
					attr := &token.Attr[i]
					if attr.Key == "src" && attr.Namespace == "" {
						if target := rewrite(attr.Val); target != attr.Val {
							attr.Val = target
							raw = token.String()
						}
					}
				}
			}
		}
		result.WriteString(raw)
	}
	return result.String()
}

func (inputs *outputInputs) localReference(target string) (*url.URL, string) {
	ref, err := url.Parse(string(util.URLEscape([]byte(target), true)))
	if err != nil {
		return &url.URL{}, ""
	}
	if ref.IsAbs() || ref.Host != "" || ref.Path == "" || strings.HasPrefix(target, "//") {
		return nil, ""
	}
	if strings.HasPrefix(ref.Path, "/") || strings.HasSuffix(ref.Path, "/") {
		return ref, ""
	}
	path := filepath.Join(inputs.outputDir, filepath.FromSlash(ref.Path))
	if !filepath.IsLocal(path) || strings.EqualFold(filepath.Ext(path), ".md") ||
		strings.EqualFold(filepath.Base(path), "mind.yaml") || strings.EqualFold(filepath.Base(path), "mind-index.yaml") {
		return ref, ""
	}
	return ref, path
}

func (inputs *outputInputs) resource(staged *os.Root, path string) ([]byte, error) {
	if inputs.isAsset(path) {
		if staged != nil {
			return files.ReadRegular(staged, path)
		}
		if data, ok := inputs.assets[path]; ok {
			return data, nil
		}
		return nil, fs.ErrNotExist
	}
	if data, ok := inputs.references[path]; ok {
		return data, nil
	}
	return nil, fs.ErrNotExist
}

func (inputs *outputInputs) stage(ctx context.Context, dir string, streams ProcessIO) error {
	for path, data := range inputs.assets {
		if err := ctx.Err(); err != nil {
			return err
		}
		destination := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			return previewProblem("Cannot stage the asset directory", path, err)
		}
		if err := os.WriteFile(destination, data, 0600); err != nil {
			return previewProblem("Cannot stage the asset", path, err)
		}
	}

	// Remove staged destination files before invoking a rule. A command that
	// exits zero still has to produce its declared output for this generation.
	runner := func(command, input, output string) error {
		if err := os.Remove(output); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return errPipelineOutput
		}
		var stderr pipelineStderr
		run := pipelineRunnerIn(ctx, ProcessIO{Stderr: &stderr, Run: streams.Run}, dir)
		if err := run(command, input, output); err != nil {
			return &previewCommandError{cause: err, position: stderr.position(input)}
		}
		return nil
	}
	_, _, err := runPipelineContext(ctx, dir, filepath.Join(dir, inputs.assetsDir), inputs.rules, false, runner, pipelineInventory{strict: true})
	var diagnostic *outputPreviewError
	if err != nil && !errors.As(err, &diagnostic) && ctx.Err() == nil {
		return previewProblem("Cannot run the configured asset pipeline", "", err)
	}
	return err
}

type outputPreviewError struct {
	message string
}

func (err *outputPreviewError) Error() string { return err.message }

// Keep authored content, shell commands, subprocess output, and absolute
// working paths out of the CLI and browser diagnostics.
func previewProblem(message, path string, cause error) error {
	if path != "" {
		message += " (" + safePreviewLabel(path) + ")"
	}
	switch {
	case errors.Is(cause, fs.ErrNotExist):
		message += ": file not found"
	case errors.Is(cause, fs.ErrPermission):
		message += ": access denied"
	case errors.Is(cause, fs.ErrInvalid):
		message += ": expected a regular project file"
	}
	return &outputPreviewError{message: message}
}

func safePreviewLabel(label string) string {
	label = strings.ToValidUTF8(label, "")
	const maxBytes = 120
	for offset := range label {
		if offset >= maxBytes {
			label = label[:offset] + "…"
			break
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, label)
}

var errPipelineOutput = errors.New("the stage did not produce a regular output file")

type pipelineStderr struct {
	bytes.Buffer
}

func (stderr *pipelineStderr) Write(data []byte) (int, error) {
	const limit = 4096
	count := len(data)
	if remaining := limit - stderr.Len(); remaining > 0 {
		_, _ = stderr.Buffer.Write(data[:min(remaining, count)])
	}
	return count, nil
}

func (stderr *pipelineStderr) position(input string) string {
	// D2 includes the input path and line/column even when its diagnostic
	// quotes authored text. Release only the numeric location.
	for _, path := range []string{input, filepath.Base(input)} {
		_, rest, ok := strings.Cut(stderr.String(), path+":")
		if ok {
			if match := pipelinePosition.FindString(rest); match != "" {
				return match
			}
		}
	}
	return ""
}

var pipelinePosition = regexp.MustCompile(`^[0-9]{1,9}:[0-9]{1,9}\b`)

type previewCommandError struct {
	cause    error
	position string
}

func (err *previewCommandError) Error() string { return "asset pipeline command failed" }
func (err *previewCommandError) Unwrap() error { return err.cause }

func outputPipelineError(stage PipelineStage, err error) error {
	reason := "could not execute the command"
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ProcessState != nil:
		reason = exit.ProcessState.String()
		if exit.ExitCode() == 127 {
			reason += " (command not found)"
		}
	case errors.Is(err, errPipelineOutput):
		reason = errPipelineOutput.Error()
	}
	input := safePreviewLabel(stage.Input)
	var command *previewCommandError
	if errors.As(err, &command) && command.position != "" {
		input += ":" + command.position
	}
	return &outputPreviewError{message: fmt.Sprintf("Pipeline rule %q failed for %q: %s",
		safePreviewLabel(stage.Rule), input, reason)}
}
