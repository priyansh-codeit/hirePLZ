package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	redisstore "github.com/gofiber/storage/redis/v3"
	"github.com/priyansh-codeit/hirePLZ/internal/api"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func main() {
	database := os.Getenv("DATABASE_URL")
	demo := os.Getenv("DEMO_MODE") == "true"
	if database == "" && !demo {
		log.Fatal("DATABASE_URL is required, or set DEMO_MODE=true")
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" && demo {
		var bytes [32]byte
		rand.Read(bytes[:])
		secret = hex.EncodeToString(bytes[:])
		log.Print("using an ephemeral demo session secret")
	}
	if len(secret) < 32 {
		log.Fatal("JWT_SECRET must contain at least 32 characters")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := storage.Open(ctx, database, demo)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	origin := strings.TrimRight(os.Getenv("PUBLIC_ORIGIN"), "/")
	if !demo && origin == "" {
		log.Fatal("PUBLIC_ORIGIN is required for non-demo mode")
	}
	var rateStore fiber.Storage
	if address := os.Getenv("REDIS_URL"); address != "" {
		rateStore = redisstore.NewWithContext(ctx, redisstore.Config{URL: address})
		defer rateStore.Close()
	}
	app := api.New(store, api.Config{RateStore: rateStore, TrustProxy: os.Getenv("TRUST_WEB_PROXY") == "true", Secret: secret, SecureCookies: strings.HasPrefix(origin, "https://"), Demo: demo, Origin: origin,
		LLMURL: os.Getenv("LLM_BASE_URL"), EmbeddingModel: os.Getenv("EMBEDDING_MODEL"), EmailNotifications: os.Getenv("SMTP_HOST") != "" && os.Getenv("NOTIFY_EMAIL_RECIPIENTS") != "", TelegramNotifications: os.Getenv("TELEGRAM_BOT_TOKEN") != "" && os.Getenv("NOTIFY_TELEGRAM_CHAT_IDS") != "", LLMKey: os.Getenv("LLM_API_KEY"), LLMModel: os.Getenv("LLM_MODEL"),
		MeiliURL: os.Getenv("MEILI_URL"), MeiliKey: os.Getenv("MEILI_MASTER_KEY")})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("API listening on :%s", port)
	log.Fatal(app.Listen(":" + port))
}
