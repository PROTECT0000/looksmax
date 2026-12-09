package db

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver for goose
	"github.com/pressly/goose/v3"
)

// Migrate applies all embedded migrations using the owner role connection string.
func Migrate(ctx context.Context, ownerURL string) error {
	sqlDB, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return fmt.Errorf("open owner connection: %w", err)
	}
	defer sqlDB.Close()
	goose.SetBaseFS(Migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	// AllowMissing: migrations are numbered in per-area ranges (001xx domain, 002xx analytics) and may land out of order.
	return goose.UpContext(ctx, sqlDB, "migrations", goose.WithAllowMissing())
}
