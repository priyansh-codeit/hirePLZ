package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/priyansh-codeit/hirePLZ/migrations"
)

func (s *Store) EnableVectors(ctx context.Context) error {
	if s.db == nil {
		return errors.New("DATABASE_URL is required")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(90174410)`); err != nil {
		return err
	}
	var applied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=2)`).Scan(&applied); err != nil {
		return err
	}
	if !applied {
		if _, err = tx.Exec(ctx, migrations.Vectors, pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES(2)`); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) EmbeddingExists(ctx context.Context, id, model, hash string) (bool, error) {
	var exists bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM job_embeddings WHERE job_id=$1 AND model=$2 AND content_hash=$3)`, id, model, hash).Scan(&exists)
	return exists, err
}

func (s *Store) SaveEmbedding(ctx context.Context, id, model, hash, vector string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO job_embeddings(job_id,model,content_hash,embedding) VALUES($1,$2,$3,$4::text::vector)
  ON CONFLICT (model,job_id) DO UPDATE SET content_hash=excluded.content_hash,embedding=excluded.embedding`, id, model, hash, vector)
	return err
}

func (s *Store) SemanticRank(ctx context.Context, model, vector string, dimensions int, ids []string) (map[string]int, error) {
	if s.db == nil {
		return nil, errors.New("DATABASE_URL is required")
	}
	rows, err := s.db.Query(ctx, `SELECT job_id FROM job_embeddings WHERE model=$1 AND job_id=ANY($2::text[])
  AND vector_dims(embedding)=$3 ORDER BY embedding <=> $4::text::vector,job_id`, model, ids, dimensions, vector)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ranks := map[string]int{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ranks[id] = len(ranks)
	}
	return ranks, rows.Err()
}
