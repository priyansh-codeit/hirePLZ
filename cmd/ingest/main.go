package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/ats"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

func main() {
	var board ats.Board
	flag.StringVar(&board.Provider, "provider", "", "greenhouse, lever, or ashby")
	flag.StringVar(&board.Slug, "board", "", "public board slug")
	flag.StringVar(&board.Company, "company", "", "display company name")
	flag.StringVar(&board.Country, "country", "", "fallback country for ambiguous locations")
	file := flag.String("catalog", "", "path to a JSON array of boards")
	allowEmpty := flag.Bool("allow-empty", false, "accept empty upstream snapshots and close previously listed jobs")
	flag.Parse()
	boards := []ats.Board{board}
	if *file != "" {
		data, err := os.ReadFile(*file)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(data, &boards); err != nil || len(boards) == 0 {
			log.Fatal("catalog must be a nonempty array of boards")
		}
	}
	db, err := store.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	failed := false
	for _, b := range boards {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		b.Provider, b.Slug = strings.ToLower(strings.TrimSpace(b.Provider)), strings.ToLower(strings.TrimSpace(b.Slug))
		jobs, err := ats.Fetch(ctx, b)
		if err == nil && len(jobs) == 0 && !*allowEmpty {
			log.Printf("%s/%s: empty snapshot skipped", b.Provider, b.Slug)
			cancel()
			continue
		}
		if err == nil {
			err = catalog.ReplaceBoard(ctx, db, b.Provider, b.Slug, jobs)
		}
		cancel()
		if err != nil {
			failed = true
			log.Printf("%s/%s: %v", b.Provider, b.Slug, err)
			continue
		}
		log.Printf("%s/%s: %d active postings", b.Provider, b.Slug, len(jobs))
	}
	if failed {
		os.Exit(1)
	}
}
