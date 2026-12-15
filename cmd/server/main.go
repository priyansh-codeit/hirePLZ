package main

import (
	"context"
	"log"
	"os"

	"github.com/priyansh-codeit/hirePLZ/internal/api"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

func main() {
	db, err := store.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if os.Getenv("SEED_DEMO") == "true" {
		if err := catalog.Seed(context.Background(), db); err != nil {
			log.Fatal(err)
		}
	}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Fatal(api.New(db).Listen(addr))
}
