package main

import (
	"context"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
	"log"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	index := catalog.NewIndex(os.Getenv("MEILI_URL"), os.Getenv("MEILI_MASTER_KEY"))
	if index == nil || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("MEILI_URL and DATABASE_URL are required")
	}
	store, err := storage.Open(ctx, os.Getenv("DATABASE_URL"), os.Getenv("DEMO_MODE") == "true")
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	jobs, err := store.Jobs(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if err := index.Replace(ctx, jobs); err != nil {
		log.Fatal(err)
	}
	log.Printf("indexed %d postings", len(jobs))
}
