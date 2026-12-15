# HirePLZ

HirePLZ is an India-first tech job catalog and application workspace. It reads public job listings from company hiring platforms and links candidates to the source. The web app, API, workers, and Chrome side panel run from this repository.

## Deploy on Vercel

Import this repository into Vercel with **Root Directory** set to the repository root and **Framework Preset** set to **Other**. Keep the install and build commands from `vercel.json`. The build publishes the SvelteKit app and its Go API to the same Vercel domain.

The default Vercel demo uses temporary storage and fictional listings. Demo accounts and saved applications can disappear when Vercel replaces a function instance. For persistent accounts and application history, add a PostgreSQL connection string as `DATABASE_URL` in the Vercel project and redeploy.

## Deploy a public website

[Deploy HirePLZ on Render](https://render.com/deploy?repo=https%3A%2F%2Fgithub.com%2Fpriyansh-codeit%2FhirePLZ%2Ftree%2Ffeat%2Ffull-stack-hireplz)

Sign in to Render with GitHub, name the Blueprint, and select **Deploy Blueprint**. Render will create a web service and a PostgreSQL database and show the public URL after the service becomes live. The website and API share that URL.

The Blueprint uses the free plans and loads labeled demo jobs. Render's free PostgreSQL database expires after 30 days. Choose a persistent database plan before using the service for long-term data storage.

## Run locally

### Docker Compose

```sh
docker compose up --build -d
```

Open [localhost:3000](http://localhost:3000). The API health check is at [localhost:8080/health](http://localhost:8080/health). Compose uses PostgreSQL and loads a small set of fictional jobs so you can try the full account and application workflow before importing live postings.

### Go and Node

Use Go 1.24+ and Node 22+. Run the following in two terminals from the repository root.

```sh
make api     # Go API on 127.0.0.1:8080 with demo data
make web     # SvelteKit dev server on 127.0.0.1:5173
```

Without `DATABASE_URL`, the API and workers share a local SQLite database at `.hireplz/hireplz.db`. Set `SQLITE_PATH` to use a different file. Copy `.env.example` for reference. Compose reads its project `.env` automatically. For native commands, export the variables into the shell or inject them through your process manager. The API applies its embedded schema and recorded database migrations at startup.

## What you can do

| Area | Behavior |
| --- | --- |
| Discover | Search in plain language and filter by location, work mode, seniority, date, and posting history. The catalog groups duplicate company/title/location listings. |
| Apply | Open the company’s posting, compare its skills with your saved CV, and print a text-based CV to PDF. |
| Track | Save roles, move them between application stages, record notes and follow-up dates, and link pasted recruiter messages. |
| Revisit | Save filters and optionally use the email or Telegram alert worker for newly matching live jobs. |
| Ask | Search through the in-app assistant. A configured OpenAI-compatible provider also supports CV edit suggestions and interview practice. |
| Extend | Use the public JSON or MCP API, or load the Chrome side panel to read a job and fill common contact fields. |

Posting-history flags mean a listing is at least 60 days old or has returned after removal at least twice. The original employer posting is the best source for current status.

## Import live jobs

The ingester supports Greenhouse, Lever, and Ashby. Each successful board snapshot is applied in a transaction. Missing jobs are soft-closed, which preserves application history. An empty response is skipped by default. Pass `-allow-empty` for a board you’ve confirmed is empty.

```sh
go run ./cmd/ingest -provider greenhouse -board cloudflare -company Cloudflare
go run ./cmd/ingest -catalog boards.example.json
```

With Compose, use the API container’s database configuration.

```sh
docker compose exec api ingest -provider greenhouse -board cloudflare -company Cloudflare
docker compose exec api alerts
```

Schedule ingestion and alerts under your deployment’s job runner. Run one alert worker per database. The worker records successful deliveries so future passes can skip them. A process failure after the provider accepts a message and before the database commit can cause a duplicate on retry. Email delivery uses SMTP with STARTTLS. Telegram delivery requires a bot token and a chat ID that has started a conversation with the bot. Provider quotas and abuse controls are deployment responsibilities.

For a live-only instance, set `SEED_DEMO=false` before the first start on a fresh database. Demo records are labeled and have no external application link.

## Public API

```sh
curl 'http://localhost:8080/api/v1/jobs?country=India&q=backend&limit=5'
curl 'http://localhost:8080/api/v1/jobs?country=&q=react'
curl 'http://localhost:8080/api/v1/market'
```

| Endpoint | Access |
| --- | --- |
| `GET /health` | Public readiness |
| `GET /api/v1/jobs` | Public search with `q`, `country`, `city`, `mode`, `level`, `posted`, `signal`, `sort`, `page`, and `limit` |
| `GET /api/v1/jobs/:id` | Public job detail, including closed roles |
| `GET /api/v1/market` | Public open roles by city |
| `POST /api/v1/mcp` | Public Streamable HTTP JSON-RPC with the read-only `search_jobs` tool |
| `/api/v1/auth/*` | Account registration, sign-in, account lookup, and logout |
| `/api/v1/applications`, `/searches`, `/profile`, `/fit`, `/inbox`, `/assistant` | Session required, scoped to the signed-in account |

Search defaults to India. Pass an empty `country` to search worldwide. List responses include `data` and `meta`. Single responses use `data`, and API errors use `error`. Apps connecting with MCP should use the site’s `/api/v1/mcp` URL.

## Application architecture

- `web/` renders the SvelteKit interface and proxies same-origin requests to the Go API.
- `internal/api/` serves Fiber routes for catalog access, password accounts, the private workspace, AI assistance, and MCP.
- `internal/store/` owns the SQL schema and startup migrations. The same schema runs on SQLite and PostgreSQL.
- `internal/catalog/` implements catalog search, deduplication, and the posting lifecycle.
- `internal/ats/` adapts public ATS feeds. `cmd/ingest` and `cmd/alerts` are run-once workers.
- `extension/` is a Chrome Manifest V3 side panel. Load it unpacked in Chrome Developer mode. Its local profile stays in Chrome storage. Page reading and contact-field filling each require a click.

The self-hostable stack uses SQL-backed search, password accounts, printable CVs, and a manual recruiter inbox. It covers the main product workflows from the design brief. The larger infrastructure in that brief, including Meilisearch, pgvector embeddings, Redis, S3, OAuth, a connected email inbox, and observability services, is outside this implementation.

## Deployment and verification

Set the public web origin (`WEB_ORIGIN` with Compose, `ORIGIN` for Node), give PostgreSQL a deployment-specific password and matching `DATABASE_URL`, and enable `COOKIE_SECURE=true` behind HTTPS. The Compose ports bind to the local host for development and reverse-proxy deployments.

Set `LLM_BASE_URL`, `LLM_MODEL`, and `LLM_API_KEY` to enable interview and CV assistance. CV tailoring sends the selected role and CV content to the configured provider only after the user submits a tailoring request.

```sh
go test ./...
go vet ./...
cd web && npm ci && npm run check && npm run build
```

The database integration test defaults to an isolated SQLite file. Point `HIREPLZ_TEST_DATABASE_URL` at a disposable PostgreSQL database to run the same test on PostgreSQL.

## License

[MIT](LICENSE)
