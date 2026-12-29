package db

import (
	"context"
	"embed"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

//go:embed 0*.sql
var migrations embed.FS

func Migrate(ctx context.Context, p *pgxpool.Pool) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock(353501);create table if not exists public.kw_migrations(name text primary key,applied timestamptz default now())"); err != nil {
		return err
	}
	files, _ := migrations.ReadDir(".")
	for _, f := range files {
		var done bool
		if err = tx.QueryRow(ctx, "select exists(select from public.kw_migrations where name=$1)", f.Name()).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		raw, _ := migrations.ReadFile(f.Name())
		sql := strings.Replace(string(raw), "BEGIN;", "", 1)
		sql = strings.TrimSuffix(strings.TrimSpace(sql), "COMMIT;")
		if _, err = tx.Exec(ctx, sql); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		if _, err = tx.Exec(ctx, "insert into public.kw_migrations(name) values($1)", f.Name()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
