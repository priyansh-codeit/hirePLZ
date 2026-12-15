package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/sources"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func run() error {
	provider := flag.String("provider", os.Getenv("INGEST_PROVIDER"), "ATS provider")
	board := flag.String("board", "", "ATS board identifier to add")
	company := flag.String("company", "", "company name for a new board")
	flag.Parse()
	if flag.NArg() > 1 {
		return errors.New("expected at most one provider")
	}
	if flag.NArg() == 1 {
		*provider = flag.Arg(0)
	}
	*provider = strings.ToLower(strings.TrimSpace(*provider))
	if *provider != "" && sources.Providers[*provider] == nil {
		return errors.New("unsupported provider (use greenhouse or lever)")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	store, err := storage.Open(ctx, os.Getenv("DATABASE_URL"), false)
	if err != nil {
		return err
	}
	defer store.Close()
	var boards []storage.Board
	if *board != "" {
		b := storage.Board{Provider: *provider, Key: strings.ToLower(strings.TrimSpace(*board)), Company: strings.TrimSpace(*company)}
		if !sources.Valid(b) {
			return errors.New("provide a valid -provider, -board and -company")
		}
		boards = []storage.Board{b}
	} else {
		boards, err = store.Boards(ctx, *provider)
		if err != nil {
			return err
		}
	}
	client := &http.Client{Timeout: 25 * time.Second}
	var failures []error
	for _, b := range boards {
		adapter := sources.Providers[b.Provider]
		if adapter == nil {
			failures = append(failures, errors.New("unknown provider "+b.Provider))
			continue
		}
		capturedAt := time.Now().UTC()
		jobs, err := adapter(ctx, client, b)
		if err == nil && *board != "" {
			err = store.Board(ctx, b)
		}
		if err == nil {
			err = store.ReplaceBoard(ctx, b, jobs, capturedAt)
		}
		if err != nil {
			log.Printf("%s/%s: %v", b.Provider, b.Key, err)
			failures = append(failures, err)
		} else {
			log.Printf("%s/%s: %d active postings", b.Provider, b.Key, len(jobs))
		}
	}
	return errors.Join(failures...)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
