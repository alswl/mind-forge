package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"sync/atomic"

	"github.com/alswl/mind-forge/pkg/services/build"
)

func ServeFile(ctx context.Context, source build.FileBuild, watch, includePrivate bool, announce func(string) error, report func(error) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var current atomic.Pointer[build.FilePreview]
	if watch {
		ready := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- source.WatchPreview(ctx, includePrivate, func(page *build.FilePreview, err error) error {
				if err != nil {
					return report(err)
				}
				if current.Swap(page) == nil {
					close(ready)
				}
				return nil
			})
			cancel()
		}()
		select {
		case <-ready:
		case <-ctx.Done():
			return <-done
		}
		err := serveFile(ctx, &current, announce)
		cancel()
		return errors.Join(err, <-done)
	}
	page, err := source.Preview(ctx, includePrivate)
	if err != nil {
		return fmt.Errorf("build %q: %w", source.Source, err)
	}
	current.Store(page)
	return serveFile(ctx, &current, announce)
}

func serveFile(ctx context.Context, current *atomic.Pointer[build.FilePreview], announce func(string) error) error {
	if ctx.Err() != nil {
		return nil
	}
	return serveLocal(ctx, DefaultAddress, func(host, prefix string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			serveFileRequest(w, r, host, prefix, current.Load())
		})
	}, announce)
}

func serveFileRequest(w http.ResponseWriter, r *http.Request, host, prefix string, page *build.FilePreview) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	endpoint, ok := strings.CutPrefix(r.URL.Path, prefix)
	if r.Host != host || !ok {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if endpoint == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, page.HTML)
		}
		return
	}
	id, ok := strings.CutPrefix(endpoint, "resources/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	file, err := page.OpenResource(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	serveResource(w, r, path.Base(id), file)
}
