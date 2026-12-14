CREATE TABLE IF NOT EXISTS jobs (
    id text PRIMARY KEY,
    provider text NOT NULL,
    board text NOT NULL,
    source_id text NOT NULL,
    fingerprint text NOT NULL,
    payload jsonb NOT NULL,
    first_seen timestamptz NOT NULL DEFAULT now(),
    closed boolean NOT NULL DEFAULT false,
    UNIQUE (provider, board, source_id)
);
CREATE INDEX IF NOT EXISTS jobs_active_fingerprint ON jobs (fingerprint, first_seen) WHERE NOT closed;
CREATE TABLE IF NOT EXISTS boards (
    provider text NOT NULL,
    board text NOT NULL,
    company text NOT NULL,
    last_crawl_at timestamptz,
    PRIMARY KEY (provider, board)
);
CREATE TABLE IF NOT EXISTS accounts (
    email text PRIMARY KEY,
    password_hash bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS workspace (
    owner text NOT NULL,
    kind text NOT NULL,
    id text NOT NULL,
    payload jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner, kind, id)
);
CREATE INDEX IF NOT EXISTS workspace_kind ON workspace (kind, owner);
CREATE TABLE IF NOT EXISTS notification_deliveries (
    owner text NOT NULL,
    search_id text NOT NULL,
    job_id text NOT NULL,
    delivered_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner, search_id, job_id)
);
