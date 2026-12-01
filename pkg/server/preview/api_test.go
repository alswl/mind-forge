package preview

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIRejectsHostTokenMethodAndMalformedQuery(t *testing.T) {
	handler := api{host: "127.0.0.1:1234", prefix: "/key/"}
	const base = "http://127.0.0.1:1234"
	for _, test := range []struct {
		method, target, code string
		status               int
	}{
		{"GET", "http://wrong/key/api/v1/versions", "not_found", 404},
		{"GET", base + "/api/v1/versions", "not_found", 404},
		{"POST", base + "/key/api/v1/versions", "method_not_allowed", 405},
		{"GET", base + "/key/api/v1/compare?base=1&base=2&target=worktree", "invalid_request", 400},
		{"GET", base + "/key/api/v1/compare?base=%zz&target=worktree", "invalid_request", 400},
	} {
		t.Run(test.target, func(t *testing.T) {
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest(test.method, test.target, nil))
			require.Equal(t, test.status, res.Code)
			require.Contains(t, res.Body.String(), `"code":"`+test.code+`"`)
			require.Equal(t, "no-store", res.Header().Get("Cache-Control"))
		})
	}
}
