package vercelhttp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/priyansh-codeit/hirePLZ/internal/api"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

var (
	mu      sync.Mutex
	backend http.HandlerFunc
)

func Handler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("_hireplz_path")
	if path != "/health" && path != "/mcp" && !strings.HasPrefix(path, "/api/v1/") {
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

	database := os.Getenv("DATABASE_URL")
	demo := database == "" || os.Getenv("DEMO_MODE") == "true"
	secret := os.Getenv("JWT_SECRET")
	if secret == "" && database == "" {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return nil, err
		}
		secret = hex.EncodeToString(key[:])
	}
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 characters")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	store, err := storage.Open(ctx, database, demo)
	if err != nil {
		return nil, err
	}
	if database != "" {
		if err := store.Migrate(ctx); err != nil {
			store.Close()
			return nil, err
		}
	}
	backend = adaptor.FiberApp(api.New(store, api.Config{
		Secret: secret, SecureCookies: true, Demo: demo,
		Origin: strings.TrimRight(os.Getenv("PUBLIC_ORIGIN"), "/"),
		LLMURL: os.Getenv("LLM_BASE_URL"), LLMKey: os.Getenv("LLM_API_KEY"), LLMModel: os.Getenv("LLM_MODEL"),
		EmbeddingModel: os.Getenv("EMBEDDING_MODEL"), MeiliURL: os.Getenv("MEILI_URL"), MeiliKey: os.Getenv("MEILI_MASTER_KEY"),
	}))
	return backend, nil
}
