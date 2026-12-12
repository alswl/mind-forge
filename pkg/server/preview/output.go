package preview

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/alswl/mind-forge/pkg/services/build"
)

//go:embed assets/output-live.js
var outputLiveScript string

type outputStatus struct {
	Attempt    uint64  `json:"attempt"`
	Generation uint64  `json:"generation"`
	State      string  `json:"state"`
	Diagnostic *string `json:"diagnostic"`
}

type outputSession struct {
	status            outputStatus
	current, previous *build.OutputPreview
}

func (session outputSession) next(page *build.OutputPreview, err error) outputSession {
	session.status.Attempt++
	if err != nil {
		message := err.Error()
		session.status.State = "failed"
		session.status.Diagnostic = &message
		return session
	}
	session.status.Generation++
	session.status.State = "ready"
	session.status.Diagnostic = nil
	session.previous, session.current = session.current, page
	return session
}

func ServeOutput(ctx context.Context, source build.OutputPreviewSource, watch bool, announce func(string) error, report func(error) error) error {
	var session atomic.Pointer[outputSession]
	session.Store(&outputSession{})
	serve := func(ctx context.Context) error {
		return serveLocal(ctx, DefaultAddress, func(host, prefix string) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				session.Load().serve(w, r, host, prefix, watch)
			})
		}, announce)
	}
	if !watch {
		page, err := source.Preview(ctx, 1)
		if err != nil {
			return err
		}
		next := session.Load().next(page, nil)
		session.Store(&next)
		return serve(ctx)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- source.Watch(ctx, func(page *build.OutputPreview, err error) error {
			prior := session.Load()
			next := prior.next(page, err)
			session.Store(&next)
			if err != nil {
				return report(err)
			}
			if prior.current == nil {
				close(ready)
			}
			return nil
		})
		cancel()
	}()
	select {
	case <-ctx.Done():
		return <-done
	case <-ready:
		err := serve(ctx)
		cancel()
		return errors.Join(err, <-done)
	}
}

func (session *outputSession) serve(w http.ResponseWriter, r *http.Request, host, prefix string, watch bool) {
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
	switch endpoint {
	case "":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		if r.Method == http.MethodGet {
			html := session.current.HTML
			if watch {
				html = liveOutputHTML(html, session.status.Generation)
			}
			_, _ = io.WriteString(w, html)
		}
	case "live.js":
		if !watch {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, outputLiveScript)
		}
	case "status":
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			return
		}
		writeJSON(w, http.StatusOK, session.status)
	default:
		session.serveOutputResource(w, r, endpoint)
	}
}

func liveOutputHTML(html string, generation uint64) string {
	// These markers are part of the generated document shell. Keep the
	// publication body and its generation-specific resource URLs untouched.
	html = strings.Replace(html, "script-src ", "script-src 'self' ", 1)
	html = strings.Replace(html, "connect-src 'none'", "connect-src 'self'", 1)
	script := `<script defer src="live.js" data-generation="` + strconv.FormatUint(generation, 10) + `"></script>`
	html = strings.Replace(html, "</head>", script+"</head>", 1)
	const alert = `<aside id="mf-output-preview-error" hidden role="alert" style="border:1px solid currentColor;padding:.75rem;margin-bottom:1.5rem"><strong>Preview build failed</strong><p></p></aside>`
	return strings.Replace(html, "<body>", "<body>"+alert, 1)
}

func (session *outputSession) serveOutputResource(w http.ResponseWriter, r *http.Request, endpoint string) {
	resource, ok := strings.CutPrefix(endpoint, "resources/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	generation, id, _ := strings.Cut(resource, "/")
	page := session.current
	if generation != strconv.FormatUint(session.status.Generation, 10) {
		page = nil
		if generation == strconv.FormatUint(session.status.Generation-1, 10) {
			page = session.previous
		}
	}
	if page != nil {
		if data, ok := page.Resource(id); ok {
			serveResource(w, r, path.Base(id), strings.NewReader(data))
			return
		}
	}
	http.NotFound(w, r)
}
