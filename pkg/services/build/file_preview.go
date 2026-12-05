package build

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	files "github.com/alswl/mind-forge/pkg/dal/preview"
	"github.com/yuin/goldmark/util"
)

// FilePreview keeps the document and its resource allowlist together.
type FilePreview struct {
	HTML          string
	sourcePath    string
	sourceAtBuild os.FileInfo
	references    map[string]string
}

func (build FileBuild) Preview(ctx context.Context, includePrivate bool) (*FilePreview, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Stat(build.Source)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("input must be a regular file")
	}
	sourceDir, err := filepath.EvalSymlinks(filepath.Dir(build.Source))
	if err != nil {
		return nil, err
	}
	sourcePath := filepath.Join(sourceDir, filepath.Base(build.Source))
	preview := &FilePreview{sourcePath: build.Source, sourceAtBuild: info, references: make(map[string]string)}
	preview.HTML, err = build.renderFile(includePrivate, htmlReferenceTransformer(func(target string) string {
		ref, err := url.Parse(string(util.URLEscape([]byte(target), true)))
		if err != nil || ref.IsAbs() || ref.Host != "" || ref.Path == "" || strings.HasPrefix(target, "//") || strings.HasPrefix(ref.Path, "/") {
			return target
		}
		path := filepath.Join(sourceDir, filepath.FromSlash(ref.Path))
		if strings.HasSuffix(ref.Path, "/") {
			return target
		}
		if path == sourcePath {
			ref.Path, ref.RawPath = "./", ""
			return ref.String()
		}

		id := fmt.Sprintf("%x/%s", sha256.Sum256([]byte(path)), filepath.Base(path))
		preview.references[id] = path
		ref.Path, ref.RawPath = "resources/"+id, ""
		ref.RawPath = strings.ReplaceAll(ref.EscapedPath(), "&", "%26")
		return ref.String()
	}))
	if err != nil {
		return nil, err
	}
	current, err := os.Stat(build.Source)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, current) {
		return nil, errors.New("source was replaced during the build")
	}
	return preview, ctx.Err()
}

func (build FileBuild) WatchPreview(ctx context.Context, includePrivate bool, report func(*FilePreview, error) error) error {
	return build.watch(ctx, func() error {
		preview, err := build.Preview(ctx, includePrivate)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			err = fmt.Errorf("build %q: %w", build.Source, err)
		}
		return report(preview, err)
	}, func(err error) error { return report(nil, err) })
}

func (preview *FilePreview) OpenResource(id string) (*os.File, error) {
	path, ok := preview.references[id]
	if !ok {
		return nil, fs.ErrNotExist
	}
	volume := filepath.VolumeName(path)
	root, err := os.OpenRoot(volume + string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := files.OpenRegular(root, strings.TrimLeft(path[len(volume):], string(filepath.Separator)))
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || os.SameFile(info, preview.sourceAtBuild) {
		file.Close()
		return nil, fs.ErrPermission
	}
	// A failed rebuild can leave this page serving after the source was replaced.
	// Compare against the live source using the identity of the open resource.
	current, err := os.Stat(preview.sourcePath)
	if (err != nil && !errors.Is(err, fs.ErrNotExist)) || (current != nil && os.SameFile(info, current)) {
		file.Close()
		return nil, fs.ErrPermission
	}
	return file, nil
}
