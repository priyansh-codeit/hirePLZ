CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS job_embeddings (
    job_id text NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    model text NOT NULL,
    content_hash text NOT NULL,
    embedding vector NOT NULL,
    PRIMARY KEY (model, job_id)
);
