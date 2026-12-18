// Package store is the api's database access: a connection pool, migrations and small query helpers.
package store

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thedevopshackathon-cssc/platform/services/api/migrations"
)

// Store wraps the pool.
type Store struct {
	Pool *pgxpool.Pool
}

// Open connects and applies any migrations that have not run yet.
func Open(ctx context.Context, url string) (*Store, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("store: parse database url: %w", err)
	}
	config.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	store := &Store{Pool: pool}
	if err := store.Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return store, nil
}

// Close releases the pool.
func (store *Store) Close() { store.Pool.Close() }

// Migrate runs every embedded .sql file that is not recorded yet, in name order, each in its own transaction.
func (store *Store) Migrate(ctx context.Context) error {
	if _, err := store.Pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("store: create schema_migrations: %w", err)
	}
	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		return err
	}
	names := []string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		if err := store.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		sql, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			return err
		}
		// Each file already wraps itself in BEGIN and COMMIT, so run it as one batch and record it after.
		if _, err := store.Pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("store: migration %s: %w", name, err)
		}
		if _, err := store.Pool.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			return err
		}
	}

	return nil
}

// InTx runs work in a transaction and commits it, or rolls back if work returns an error.
func (store *Store) InTx(ctx context.Context, work func(tx pgx.Tx) error) error {
	tx, err := store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := work(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
