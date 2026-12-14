package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	store, err := storage.Open(ctx, os.Getenv("DATABASE_URL"), false)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	log.Print("database migrated")
}
