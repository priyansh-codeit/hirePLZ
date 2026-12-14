package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/embedding"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func run() error {
	limit := flag.Int("limit", 100, "maximum changed postings to embed per run")
	flag.Parse()
	if *limit < 1 {
		return errors.New("limit must be positive")
	}
	client := embedding.Client{Base: os.Getenv("LLM_BASE_URL"), Key: os.Getenv("LLM_API_KEY"), Model: os.Getenv("EMBEDDING_MODEL")}
	if !client.Enabled() {
		return errors.New("LLM_BASE_URL and EMBEDDING_MODEL are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	store, err := storage.Open(ctx, os.Getenv("DATABASE_URL"), false)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.EnableVectors(ctx); err != nil {
		return err
	}
	jobs, err := store.Jobs(ctx)
	if err != nil {
		return err
	}
	count := 0
	for _, job := range jobs {
		info := strings.Join([]string{job.Title, job.Company, job.Location, strings.Join(job.Skills, ", "), job.Description}, "\n")
		runes := []rune(info)
		if len(runes) > 12000 {
			info = string(runes[:12000])
		}
		digest := sha256.Sum256([]byte(info))
		hash := hex.EncodeToString(digest[:])
		exists, err := store.EmbeddingExists(ctx, job.ID, client.Model, hash)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		vector, _, err := client.Vector(ctx, info)
		if err != nil {
			return fmt.Errorf("embed %s: %w", job.ID, err)
		}
		if err := store.SaveEmbedding(ctx, job.ID, client.Model, hash, vector); err != nil {
			return err
		}
		count++
		if count >= *limit {
			break
		}
	}
	log.Printf("updated %d job embeddings", count)
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
