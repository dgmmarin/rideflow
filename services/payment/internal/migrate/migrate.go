// Package migrate applies embedded SQL migrations on startup.
package migrate

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed sql/0001_init.up.sql
var initSQL string

func Run(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS _migrations (version TEXT PRIMARY KEY)`)
	if err != nil {
		return err
	}
	migrations := []struct {
		version string
		sql     string
	}{
		{"0001_init.up", initSQL},
	}
	for _, m := range migrations {
		var exists bool
		_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM _migrations WHERE version=$1)`, m.version).Scan(&exists)
		if exists {
			continue
		}
		if _, err := pool.Exec(ctx, m.sql); err != nil {
			return fmt.Errorf("migration %s: %w", m.version, err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO _migrations(version) VALUES($1)`, m.version); err != nil {
			return err
		}
		slog.Info("migration applied", "version", m.version)
	}
	return nil
}
