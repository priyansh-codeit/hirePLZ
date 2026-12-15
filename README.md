# hirePLZ

hirePLZ is an India-first job discovery and application workspace. It reads postings from employers’ public ATS boards and lets people search, save, compare and track roles.

## Run locally

Start the stack with Docker Compose.

```sh
cp .env.example .env
make up
curl http://localhost:8080/health
```

Open **http://localhost:3000**. Choose **Continue as guest** or register a local account. The default settings include clearly labeled example jobs and persist workspace records in Postgres. Set a stable `JWT_SECRET` in `.env` to keep sessions across restarts.

With Go 1.26+ and Node.js 24, run the demo in two terminals without PostgreSQL or Redis.

```sh
DEMO_MODE=true PUBLIC_ORIGIN=http://localhost:5173 go run ./cmd/server
```

```sh
cd web
npm ci
npm run dev
```

Open **http://localhost:5173**. This demo stores accounts and workspace changes in memory. Use the same hostname in `PUBLIC_ORIGIN` and the browser.

## Use real postings

Set `DEMO_MODE=false`, a strong `JWT_SECRET` and the actual frontend `PUBLIC_ORIGIN`. Start the stack, then add employer boards you are authorized to crawl. The board ID is the final identifier in the Greenhouse or Lever board URL.

```sh
docker compose exec api ingest -provider greenhouse -board BOARD_ID -company "Company name"
docker compose exec api ingest -provider lever -board BOARD_ID -company "Company name"
make ingest
make reindex
```

Crawler runs validate board data before updating the catalogue and soft-close jobs missing from a successful fetch. They keep a stable posting ID and deduplicate active listings across boards. Search works directly from Postgres, with Meilisearch ranking available after indexing. Run `make ingest` and `make reindex` periodically on the same host.

## What you can use

| Area | Features |
| --- | --- |
| Discover | Plain-language filters, location and work-mode filters, company links, saved jobs and searches, and market summaries |
| Apply | CV builder with two print layouts, PDF export through the browser, skill coverage and skill reordering based on a posting |
| Track | Application stages, dated follow-ups and manually imported recruiter replies with application matching |
| Ask | Catalogue search in the in-app assistant, plus optional interview and CV coaching through an OpenAI-compatible endpoint |
| Integrate | Public JSON API, read-only MCP server and a Chrome side panel that previews contact fields before filling them |

- To deliver **email or Telegram alerts**, configure a provider and an operator-managed allowlist of verified destination addresses or chat IDs. Run `make notify` on a schedule. In-app saved searches can be opened at any time.
- To enable **AI coaching**, set `LLM_BASE_URL`, `LLM_API_KEY` if needed, and `LLM_MODEL`. CV coaching sends selected saved CV fields to the configured endpoint. Users control which CV draft changes they save.
- To enable **semantic search**, set `EMBEDDING_MODEL` with the same endpoint, use the pgvector database, and run `make embed` to index changed postings. Sign in with an account and select **Semantic** in the sort menu. This sends the search phrase to the configured embedding provider.
- To load the **Chrome extension**, open `chrome://extensions`, enable Developer mode, and load the `extension/` directory unpacked. Click the extension icon on an HTTPS posting. Skills and contact details can optionally be saved on the device.

## API and MCP

```sh
curl 'http://localhost:8080/api/v1/jobs?q=backend%20fresher%20in%20Bengaluru'
curl 'http://localhost:8080/api/v1/jobs?country=Global&mode=Remote&limit=10'
curl 'http://localhost:8080/api/v1/analytics?country=India'
```

Configure an MCP client with the Streamable HTTP URL `http://localhost:3000/mcp` for `search_jobs` and `get_job`. See [architecture and API](docs/architecture.md) for the routes, worker behavior and scope.

## Checks

```sh
make verify
```

Licensed under [MIT](LICENSE).

## Vercel

Deploy the repository root with **Framework Preset** set to **Other**. The install and build commands in `vercel.json` package SvelteKit and the Go API under one domain. After deploying, visit `/health` to verify the API is ready.

Without `DATABASE_URL`, the site opens in demo mode with sample jobs and temporary workspace data. To persist accounts and workspace data, configure `DATABASE_URL` and a stable `JWT_SECRET` of at least 32 characters. Optionally set `PUBLIC_ORIGIN` to your production HTTPS URL.
