package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

func Open() (*sql.DB, error) {
	driver, dsn := "pgx", os.Getenv("DATABASE_URL")
	if dsn == "" {
		driver, dsn = "sqlite", os.Getenv("SQLITE_PATH")
		if dsn == "" {
			dsn = ".hireplz/hireplz.db"
		}
		if err := os.MkdirAll(filepath.Dir(dsn), 0700); err != nil {
			return nil, err
		}
		dsn = "file:" + dsn + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		if driver == "pgx" {
			_, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(578241)")
		}
	}
	if err == nil {
		for _, stmt := range strings.Split(schema, ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err = tx.ExecContext(ctx, stmt); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = migrate(ctx, tx)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize database: %w", err)
	}
	return db, nil
}

func migrate(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)"); err != nil {
		return err
	}
	migrations := []string{"ALTER TABLE jobs ADD COLUMN relists INTEGER NOT NULL DEFAULT 0"}
	for i, statement := range migrations {
		var version int
		err := tx.QueryRowContext(ctx, "SELECT version FROM schema_migrations WHERE version=$1", i+1).Scan(&version)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations(version) VALUES($1)", i+1); err != nil {
			return err
		}
	}
	return nil
}

func ID() string {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(value[:])
}

func Now() int64 { return time.Now().Unix() }
