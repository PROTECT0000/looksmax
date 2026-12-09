// Package db owns the Postgres connection pool and the row-level-security transaction helpers.
//
// Every query that touches per-user data MUST run inside WithUserTx, which binds the user id to the
// transaction (set_config('app.user_id', ..., true)). RLS policies compare rows against that value,
// so a query outside WithUserTx simply sees no per-user rows.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

//go:embed migrations/*.sql
var Migrations embed.FS

type DB struct {
	Pool *pgxpool.Pool
}

// ErrNoUser is returned when WithUserTx is called with a zero user id.
var ErrNoUser = errors.New("db: user id required for user transaction")

func Open(ctx context.Context, url string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvector.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

func (d *DB) Close() { d.Pool.Close() }

// WithUserTx runs fn in a transaction bound to userID; RLS policies restrict every statement to that user.
func (d *DB) WithUserTx(ctx context.Context, userID uuid.UUID, fn func(tx pgx.Tx) error) error {
	if userID == uuid.Nil {
		return ErrNoUser
	}
	return pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", userID.String()); err != nil {
			return fmt.Errorf("bind user to transaction: %w", err)
		}
		return fn(tx)
	})
}

// WithSystemTx runs fn in a transaction with no user bound. Only shared catalogs and
// SECURITY DEFINER functions (auth_*, jobs_*, catalog_*) are reachable from it.
func (d *DB) WithSystemTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, d.Pool, fn)
}

// UserTxFunc is the signature passed to modules that need RLS-scoped access without holding *DB.
type UserTxFunc func(ctx context.Context, userID uuid.UUID, fn func(tx pgx.Tx) error) error
