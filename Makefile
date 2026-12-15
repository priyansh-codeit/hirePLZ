.PHONY: help up down migrate ingest reindex embed notify sqlc verify

help:
	@printf '%s\n' 'make up       Build and start the local app' \
	  'make down     Stop containers and retain data' \
	  'make migrate  Apply database migrations' \
	  'make ingest   Crawl saved ATS boards' \
	  'make reindex  Refresh Meilisearch' \
	  'make embed    Embed changed postings' \
	  'make notify   Deliver pending saved-search matches' \
	  'make sqlc     Regenerate typed workspace queries' \
	  'make verify   Run Go tests, Svelte checks and production build'

up:
	docker compose up --build -d

down:
	docker compose down

migrate:
	docker compose run --rm migrate

ingest:
	docker compose exec api ingest

reindex:
	docker compose exec api search-drain

embed:
	docker compose exec api embed

notify:
	docker compose exec api notify

sqlc:
	sqlc generate

verify:
	go test ./...
	cd web && npm ci && npm run check && npm run build
