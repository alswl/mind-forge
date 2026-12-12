package preview

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/stretchr/testify/require"
)

func TestManagedOutputHTTPKeepsLastSuccessAcrossFailure(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(data), 0600))
	}
	write("mind.yaml", "schema: '1'\ncontent_layout: category\n")
	write("outputs/brief/summary.md", "# Example\n\n![Figure](../../assets/brief/figure.svg)\n")
	write("assets/brief/figure.svg", "initial figure")
	source, err := build.NewOutputPreviewSource(root, root, "::brief::summary", nil, build.ProcessIO{})
	require.NoError(t, err)

	compile := func(generation uint64) *build.OutputPreview {
		t.Helper()
		page, err := source.Preview(t.Context(), generation)
		require.NoError(t, err)
		return page
	}
	const host, prefix = "127.0.0.1:1234", "/session/"
	request := func(session outputSession, method, address, route string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://"+address+route, nil)
		session.serve(w, r, host, prefix, false)
		return w
	}
	get := func(session outputSession, route string) *httptest.ResponseRecorder {
		t.Helper()
		return request(session, http.MethodGet, host, prefix+route)
	}
	resource := func(page *build.OutputPreview) string {
		t.Helper()
		match := regexp.MustCompile(`"(resources/[^"]+)"`).FindStringSubmatch(page.HTML)
		require.Len(t, match, 2)
		return match[1]
	}

	first := compile(1)
	initial := (outputSession{}).next(first, nil)
	oldURL := resource(first)
	write("assets/brief/figure.svg", "live author bytes")
	failed := initial.next(nil, errors.New("Pipeline rule diagram exited with status 1"))
	require.Equal(t, first.HTML, get(failed, "").Body.String())
	require.Equal(t, "initial figure", get(failed, oldURL).Body.String())
	status := get(failed, "status")
	require.Equal(t, "no-store", status.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"attempt":2,"generation":1,"state":"failed","diagnostic":"Pipeline rule diagram exited with status 1"}`, status.Body.String())

	second := compile(2)
	repaired := failed.next(second, nil)
	require.JSONEq(t, `{"attempt":3,"generation":2,"state":"ready","diagnostic":null}`, get(repaired, "status").Body.String())
	require.Equal(t, "live author bytes", get(repaired, resource(second)).Body.String())
	require.Equal(t, "initial figure", get(repaired, oldURL).Body.String())
	newest := repaired.next(compile(3), nil)
	require.Equal(t, http.StatusNotFound, get(newest, oldURL).Code)
	require.Equal(t, http.StatusNotFound, get(newest, "resources/3/anything/mind.yaml").Code)
	require.Equal(t, http.StatusNotFound, request(newest, http.MethodGet, "localhost:1234", prefix+"status").Code)
	require.Equal(t, http.StatusNotFound, request(newest, http.MethodGet, host, "/status").Code)
	require.Equal(t, http.StatusMethodNotAllowed, request(newest, http.MethodPost, host, prefix+"status").Code)
	require.Empty(t, request(newest, http.MethodHead, host, prefix+"status").Body.String())
}

func TestManagedOutputWatchPageSeedsRefreshFromRenderedGeneration(t *testing.T) {
	session := outputSession{
		status:  outputStatus{Generation: 7, State: "failed"},
		current: &build.OutputPreview{HTML: `<!doctype html><html><head><meta content="script-src 'sha256-example'; connect-src 'none'"></head><body>Last successful page</body></html>`},
	}
	const host, prefix = "127.0.0.1:1234", "/session/"
	get := func(route string, watch bool) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		session.serve(w, httptest.NewRequest(http.MethodGet, "http://"+host+prefix+route, nil), host, prefix, watch)
		return w
	}
	page := get("", true).Body.String()
	require.Contains(t, page, `src="live.js" data-generation="7"`)
	require.Contains(t, page, `role="alert"`)
	require.Contains(t, page, "script-src 'self' 'sha256-example'; connect-src 'self'")
	require.Contains(t, page, "Last successful page")
	require.Equal(t, session.current.HTML, get("", false).Body.String())
	require.Equal(t, http.StatusNotFound, get("live.js", false).Code)
	script := get("live.js", true)
	require.Equal(t, http.StatusOK, script.Code)
	require.Equal(t, "text/javascript; charset=utf-8", script.Header().Get("Content-Type"))
}
