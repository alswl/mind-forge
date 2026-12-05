package preview

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	core "github.com/alswl/mind-forge/pkg/services/preview"
)

type api struct {
	source *core.Source
	host   string
	prefix string
}

func (api api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Host != api.host || !strings.HasPrefix(r.URL.Path, api.prefix) {
		fail(w, 404, "not_found", "preview endpoint not found")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		fail(w, 405, "method_not_allowed", "use GET for preview requests")
		return
	}
	resourcePrefix := api.prefix + "resources/"
	endpoint := strings.TrimPrefix(r.URL.Path, api.prefix)
	switch endpoint {
	case "":
		w.Header().Set("Vary", "Accept")
		if acceptsHTML(r.Header.Get("Accept")) {
			api.browser(w, r, resourcePrefix)
			return
		}
		body, err := api.source.Render(r.Context(), resourcePrefix)
		if err != nil {
			sourceFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		fmt.Fprint(w, body)
	case "api/v1/versions":
		versions, err := api.source.Versions(r.Context())
		if err != nil {
			sourceFailure(w, err)
			return
		}
		writeJSON(w, 200, versions)
	case "api/v1/compare":
		// ParseQuery reports malformed values that URL.Query silently discards.
		query, err := parseComparisonQuery(r.URL.RawQuery)
		if err != nil {
			fail(w, 400, "invalid_request", err.Error())
			return
		}
		comparison, err := api.source.Compare(r.Context(), query.Get("base"), query.Get("target"), resourcePrefix)
		if err != nil {
			sourceFailure(w, err)
			return
		}
		writeJSON(w, 200, comparison)
	default:
		if name, ok := strings.CutPrefix(r.URL.Path, resourcePrefix); ok {
			api.resource(w, r, name)
			return
		}
		fail(w, 404, "not_found", "preview endpoint not found")
	}
}

func parseComparisonQuery(raw string) (url.Values, error) {
	query, err := url.ParseQuery(raw)
	if err != nil || len(query) != 2 || len(query["base"]) != 1 || len(query["target"]) != 1 ||
		query.Get("base") == "" || query.Get("target") == "" {
		return nil, errors.New("provide exactly one nonempty base and target")
	}
	return query, nil
}

func (api api) resource(w http.ResponseWriter, r *http.Request, name string) {
	file, err := api.source.Resource(name)
	if err != nil {
		fail(w, 404, "resource_not_found", "preview resource unavailable")
		return
	}
	defer file.Close()
	serveResource(w, r, path.Base(name), file)
}

func serveResource(w http.ResponseWriter, r *http.Request, name string, file io.ReadSeeker) {
	kind := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	if !strings.HasPrefix(kind, "image/") && !strings.HasPrefix(kind, "video/") && !strings.HasPrefix(kind, "audio/") {
		kind = "application/octet-stream"
		w.Header().Set("Content-Disposition", "attachment")
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
	http.ServeContent(w, r, name, time.Time{}, file)
}

func sourceFailure(w http.ResponseWriter, err error) {
	status, code := sourceProblem(err)
	fail(w, status, code, err.Error())
}

func sourceProblem(err error) (int, string) {
	switch {
	case errors.Is(err, core.ErrInvalidVersion):
		return 400, "invalid_version"
	case errors.Is(err, core.ErrMissingSource):
		return 404, "source_missing"
	case errors.Is(err, core.ErrUnreadable):
		return 422, "source_unreadable"
	case errors.Is(err, core.ErrTooComplex):
		return 422, "comparison_too_complex"
	default:
		return 500, "preview_failed"
	}
}

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fail(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Error problem `json:"error"`
	}{Error: problem{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
