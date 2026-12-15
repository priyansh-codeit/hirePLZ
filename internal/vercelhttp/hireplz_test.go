package vercelhttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestVercelRoutes(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SQLITE_PATH", filepath.Join(t.TempDir(), "demo.db"))

	for _, test := range []struct {
		url, contains string
		code          int
	}{
		{"/__hireplz_api?_hireplz_path=/health", "ok", http.StatusOK},
		{"/__hireplz_api?_hireplz_path=/api/v1/jobs&country=India&limit=1", "\"demo\":1", http.StatusOK},
		{"/__hireplz_api?_hireplz_path=/api/v1/auth/me", "error", http.StatusUnauthorized},
		{"/__hireplz_api?_hireplz_path=/other", "404", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodGet, test.url, nil)
		res := httptest.NewRecorder()
		Handler(res, req)
		if res.Code != test.code || !strings.Contains(res.Body.String(), test.contains) {
			t.Errorf("%s: got %d %s", test.url, res.Code, res.Body.String())
		}
	}
}
