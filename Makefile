.PHONY: up down api web test ingest alerts
up:
	docker compose up --build -d
down:
	docker compose down
api:
	SEED_DEMO=true go run ./cmd/server
web:
	cd web && npm ci && npm run dev -- --host 127.0.0.1
test:
	go test ./...
	cd web && npm ci && npm run check && npm run build
ingest:
	go run ./cmd/ingest -catalog boards.json
alerts:
	go run ./cmd/alerts
