package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/db"
	"github.com/priyansh-codeit/hirePLZ/migrations"
)

var ErrExists = errors.New("account already exists")
var ErrMissing = errors.New("record not found")

type Board struct{ Provider, Key, Company string }

type Record struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
	Updated time.Time       `json:"updatedAt"`
	Owner   string          `json:"-"`
}

type Store struct {
	queries  *db.Queries
	db       *pgxpool.Pool
	demo     []catalog.Job
	mu       sync.RWMutex
	records  map[[3]string]Record
	accounts map[string][]byte
}

func Open(ctx context.Context, url string, demo bool) (*Store, error) {
	store := &Store{records: map[[3]string]Record{}, accounts: map[string][]byte{}}
	if demo {
		store.demo = catalog.DemoJobs(time.Now())
	}
	if url == "" {
		return store, nil
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	store.db = pool
	store.queries = db.New(pool)
	return store, nil
}

func (s *Store) Close() {
	if s.db != nil {
		s.db.Close()
	}
}

func (s *Store) Migrate(ctx context.Context) error {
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
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	var applied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version=1)`).Scan(&applied); err != nil {
		return err
	}
	if !applied {
		if _, err = tx.Exec(ctx, migrations.Initial, pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version) VALUES (1)`); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) Jobs(ctx context.Context) ([]catalog.Job, error) {
	out := append([]catalog.Job{}, s.demo...)
	if s.db == nil {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `
   SELECT payload,first_seen FROM (
     SELECT DISTINCT ON (fingerprint) payload, first_seen, id
     FROM jobs WHERE NOT closed ORDER BY fingerprint, first_seen, id
   ) active ORDER BY first_seen DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var job catalog.Job
		var firstSeen time.Time
		if err := rows.Scan(&job, &firstSeen); err != nil {
			return nil, err
		}
		if job.PostedAt.IsZero() {
			job.PostedAt = firstSeen
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func (s *Store) Job(ctx context.Context, id string) (catalog.Job, error) {
	for _, job := range s.demo {
		if job.ID == id {
			return job, nil
		}
	}
	if s.db == nil {
		return catalog.Job{}, ErrMissing
	}
	var job catalog.Job
	var firstSeen time.Time
	err := s.db.QueryRow(ctx, `SELECT payload,first_seen FROM jobs WHERE id=$1 AND NOT closed`, id).Scan(&job, &firstSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return job, ErrMissing
	}
	if job.PostedAt.IsZero() {
		job.PostedAt = firstSeen
	}
	job.Ghost = time.Since(job.PostedAt) > 90*24*time.Hour
	return job, err
}

func (s *Store) Board(ctx context.Context, b Board) error {
	if s.db == nil {
		return errors.New("DATABASE_URL is required")
	}
	_, err := s.db.Exec(ctx, `INSERT INTO boards(provider,board,company) VALUES($1,$2,$3) ON CONFLICT(provider,board) DO UPDATE SET company=excluded.company`, b.Provider, b.Key, b.Company)
	return err
}

func (s *Store) Boards(ctx context.Context, provider string) ([]Board, error) {
	if s.db == nil {
		return nil, errors.New("DATABASE_URL is required")
	}
	rows, err := s.db.Query(ctx, `SELECT provider,board,company FROM boards WHERE ($1='' OR provider=$1) ORDER BY provider,board`, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Board
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.Provider, &b.Key, &b.Company); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func fingerprint(job catalog.Job) string {
	location := strings.ReplaceAll(catalog.Slug(job.Location), "bangalore", "bengaluru")
	location = strings.TrimSuffix(location, "-india")
	location = strings.TrimSuffix(location, "-remote")
	return catalog.Slug(job.Company) + "|" + catalog.Slug(job.Title) + "|" + location
}

func (s *Store) ReplaceBoard(ctx context.Context, b Board, jobs []catalog.Job, capturedAt time.Time) error {
	if s.db == nil {
		return errors.New("DATABASE_URL is required")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	updated, err := tx.Exec(ctx, `UPDATE boards SET last_crawl_at=$3 WHERE provider=$1 AND board=$2
  AND (last_crawl_at IS NULL OR last_crawl_at <= $3)`, b.Provider, b.Key, capturedAt)
	if err != nil {
		return err
	}
	if updated.RowsAffected() == 0 {
		return nil
	}
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		hash := sha256.Sum256([]byte(b.Provider + "/" + b.Key + "/" + job.SourceID))
		job.ID = catalog.Slug(job.Company+" "+job.Title) + "-" + hex.EncodeToString(hash[:8])
		ids = append(ids, job.SourceID)
		if _, err = tx.Exec(ctx, `INSERT INTO jobs(id,provider,board,source_id,fingerprint,payload)
    VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(provider,board,source_id) DO UPDATE
    SET closed=false, fingerprint=excluded.fingerprint,
        payload=excluded.payload || jsonb_build_object('id',jobs.id,
          'postedAt', CASE WHEN excluded.payload->>'postedAt' = '0001-01-01T00:00:00Z' THEN jobs.payload->'postedAt' ELSE excluded.payload->'postedAt' END)`,
			job.ID, b.Provider, b.Key, job.SourceID, fingerprint(job), job); err != nil {
			return fmt.Errorf("upsert %s: %w", job.SourceID, err)
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE jobs SET closed=true WHERE provider=$1 AND board=$2 AND NOT closed AND NOT(source_id=ANY($3::text[]))`, b.Provider, b.Key, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Register(ctx context.Context, email string, hash []byte) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.accounts[email]; ok {
			return ErrExists
		}
		s.accounts[email] = hash
		return nil
	}
	count, err := s.queries.RegisterAccount(ctx, db.RegisterAccountParams{Email: email, PasswordHash: hash})
	if err == nil && count == 0 {
		return ErrExists
	}
	return err
}

func (s *Store) Password(ctx context.Context, email string) ([]byte, error) {
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if hash, ok := s.accounts[email]; ok {
			return hash, nil
		}
		return nil, ErrMissing
	}
	data, err := s.queries.AccountPassword(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMissing
	}
	return data, err
}

func (s *Store) Records(ctx context.Context, owner, kind string) ([]Record, error) {
	out := []Record{}
	if s.db == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for _, entry := range s.records {
			if (owner == "" || entry.Owner == owner) && (kind == "" || entry.Kind == kind) {
				out = append(out, entry)
			}
		}
		return out, nil
	}
	entries, err := s.queries.ListWorkspace(ctx, db.ListWorkspaceParams{Owner: owner, Kind: kind})
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		out = append(out, Record{ID: entry.ID, Owner: entry.Owner, Kind: entry.Kind, Payload: entry.Payload, Updated: entry.UpdatedAt.Time})
	}
	return out, nil
}

func (s *Store) Save(ctx context.Context, owner, kind, id string, payload json.RawMessage) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.records[[3]string{owner, kind, id}] = Record{ID: id, Kind: kind, Owner: owner, Payload: payload, Updated: time.Now()}
		return nil
	}
	return s.queries.SaveWorkspace(ctx, db.SaveWorkspaceParams{Owner: owner, Kind: kind, ID: id, Payload: payload})
}

func (s *Store) Delete(ctx context.Context, owner, kind, id string) error {
	if s.db == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.records, [3]string{owner, kind, id})
		return nil
	}
	return s.queries.DeleteWorkspace(ctx, db.DeleteWorkspaceParams{Owner: owner, Kind: kind, ID: id})
}

func (s *Store) DeliverOnce(ctx context.Context, record Record, jobID string, send func() error) error {
	if s.db == nil {
		return errors.New("DATABASE_URL is required")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	result, err := tx.Exec(ctx, `INSERT INTO notification_deliveries(owner,search_id,job_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, record.Owner, record.ID, jobID)
	if err != nil || result.RowsAffected() == 0 {
		return err
	}
	if err = send(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
