package vercelhttp

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/priyansh-codeit/hirePLZ/internal/api"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

var (
	mu      sync.Mutex
	backend http.HandlerFunc
)

func Handler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("_hireplz_path")
	if path != "/health" && !strings.HasPrefix(path, "/api/v1/") {
		http.NotFound(w, r)
		return
	}
	handler, err := getBackend()
	if err != nil {
		log.Print("initialize HirePLZ: ", err)
		http.Error(w, "The HirePLZ API is unavailable.", http.StatusServiceUnavailable)
		return
	}

	forward := r.Clone(r.Context())
	query := forward.URL.Query()
	query.Del("_hireplz_path")
	forward.URL.RawQuery = query.Encode()
	forward.URL.Path, forward.URL.RawPath = path, ""
	forward.RequestURI = forward.URL.RequestURI()
	handler(w, forward)
}

func getBackend() (http.HandlerFunc, error) {
	mu.Lock()
	defer mu.Unlock()
	if backend != nil {
		return backend, nil
	}
	demo := os.Getenv("DATABASE_URL") == ""
	if demo && os.Getenv("SQLITE_PATH") == "" {
		_ = os.Setenv("SQLITE_PATH", filepath.Join(os.TempDir(), "hireplz-vercel-demo.db"))
	}
	if os.Getenv("COOKIE_SECURE") == "" {
		_ = os.Setenv("COOKIE_SECURE", "true")
	}
	db, err := store.Open()
	if err != nil {
		return nil, err
	}
	if os.Getenv("SEED_DEMO") != "false" || demo {
		if err := catalog.Seed(context.Background(), db); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	backend = adaptor.FiberApp(api.New(db))
	return backend, nil
}
