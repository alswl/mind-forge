package preview

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	files "github.com/alswl/mind-forge/pkg/dal/preview"
	"github.com/alswl/mind-forge/pkg/services/build"
)

const Worktree = "worktree"

var (
	ErrInvalidVersion = errors.New("select a full reachable commit ID or the worktree as target")
	ErrMissingSource  = errors.New("Markdown source is missing")
	ErrUnreadable     = errors.New("Markdown source is unreadable")
	ErrTooComplex     = errors.New("too many changed blocks to compare")
)

type Source struct {
	root *os.Root
	Path string
}

func Open(ctx context.Context, cwd, input string) (*Source, error) {
	dir, err := files.GitRoot(ctx, cwd)
	if err != nil {
		return nil, fmt.Errorf("preview requires a Git working tree: %w", err)
	}
	if input == "" {
		return nil, errors.New("provide a Markdown path")
	}
	if !filepath.IsAbs(input) {
		input = filepath.Join(cwd, input)
	}
	name, err := filepath.Rel(dir, input)
	if err != nil || !filepath.IsLocal(name) || !markdownPath(name) {
		return nil, errors.New("provide a .md or .markdown file path inside the Git working tree")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	source := &Source{root: root, Path: filepath.ToSlash(name)}
	if _, err := source.worktree(); err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return source, nil
}

func markdownPath(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

func (s *Source) Close() error { return s.root.Close() }

type Version struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type Versions struct {
	Path     string    `json:"path"`
	Commits  []Version `json:"commits"`
	Worktree Version   `json:"worktree"`
}

func commitVersion(id string) Version { return Version{ID: id, Kind: "commit"} }
func worktreeVersion() Version        { return Version{ID: Worktree, Kind: Worktree} }

func (s *Source) Versions(ctx context.Context) (Versions, error) {
	result := Versions{Path: s.Path, Commits: []Version{}, Worktree: worktreeVersion()}
	ids, err := files.Commits(ctx, s.root.Name())
	if err != nil {
		return Versions{}, err
	}
	checked := make(map[string]bool)
	for _, id := range ids {
		oid, err := files.BlobAt(ctx, s.root.Name(), id, s.Path)
		if err != nil {
			return Versions{}, err
		}
		if oid == "" {
			continue
		}
		valid, seen := checked[oid]
		if !seen {
			body, err := files.ReadBlob(ctx, s.root.Name(), oid)
			if err != nil {
				return Versions{}, fmt.Errorf("%w at commit %s: %v", ErrUnreadable, id, err)
			}
			valid = validMarkdown(body)
			checked[oid] = valid
		}
		if valid {
			result.Commits = append(result.Commits, commitVersion(id))
		}
	}
	return result, nil
}

func validMarkdown(raw []byte) bool {
	return utf8.Valid(raw) && !slices.Contains(raw, byte(0))
}

func (s *Source) worktree() (string, error) {
	raw, err := files.ReadRegular(s.root, filepath.FromSlash(s.Path))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w in the worktree at %q", ErrMissingSource, s.Path)
	}
	if err != nil {
		return "", fmt.Errorf("%w in the worktree at %q: %v", ErrUnreadable, s.Path, err)
	}
	if !validMarkdown(raw) {
		return "", fmt.Errorf("%w in the worktree at %q: expected UTF-8 text", ErrUnreadable, s.Path)
	}
	return string(raw), nil
}

func (s *Source) historical(ctx context.Context, id string) (string, error) {
	oid, err := files.BlobAt(ctx, s.root.Name(), id, s.Path)
	if err != nil {
		return "", fmt.Errorf("%w at commit %s: %v", ErrUnreadable, id, err)
	}
	if oid == "" {
		return "", fmt.Errorf("%w at %q in commit %s: expected a regular file", ErrMissingSource, s.Path, id)
	}
	raw, err := files.ReadBlob(ctx, s.root.Name(), oid)
	if err != nil {
		return "", fmt.Errorf("%w at commit %s: %v", ErrUnreadable, id, err)
	}
	if !validMarkdown(raw) {
		return "", fmt.Errorf("%w at commit %s: expected UTF-8 text", ErrUnreadable, id)
	}
	return string(raw), nil
}

func (s *Source) Render(ctx context.Context, resourcePrefix string) (string, error) {
	raw, err := s.worktree()
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return build.RenderPreviewHTML(raw, path.Base(s.Path), s.rewrite(resourcePrefix))
}

func (s *Source) WorktreeHTML(ctx context.Context, resourcePrefix string) (template.HTML, error) {
	raw, err := s.worktree()
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return build.RenderPreviewBody(raw, s.rewrite(resourcePrefix))
}

func BrowserDocument(title string, body template.HTML, style template.CSS) string {
	return build.RenderBrowserDocument(title, body, style)
}

func (s *Source) rewrite(prefix string) func(string) string {
	return func(destination string) string {
		link, err := url.Parse(destination)
		if err != nil || strings.Contains(link.Path, "\\") {
			return "about:invalid"
		}
		if link.IsAbs() || link.Host != "" || link.Path == "" {
			return destination
		}
		if !strings.HasPrefix(link.Path, "/") {
			name := path.Join(path.Dir(s.Path), link.Path)
			if resourcePath(name) {
				link.Path = prefix + name
				link.RawPath = ""
				return link.String()
			}
		}
		return "about:invalid"
	}
}

func resourcePath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return false
	}
	for component := range strings.SplitSeq(name, "/") {
		if strings.HasPrefix(component, ".") {
			return false
		}
	}
	return true
}

func (s *Source) Resource(name string) (*os.File, error) {
	if !resourcePath(name) {
		return nil, fs.ErrPermission
	}
	return files.OpenRegular(s.root, filepath.FromSlash(name))
}
