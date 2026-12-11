package storage

import (
	"context"
	"database/sql"
	"fmt"
)

func migrateV3ToV4(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin v3 to v4 sqlite migration: %w", err)
	}
	defer tx.Rollback()

	if err := checkV2Columns(ctx, tx); err != nil {
		return err
	}
	if err := checkV3Columns(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_polls_target_run_started_at ON polls(target_id, app_run_id, started_at)`); err != nil {
		return fmt.Errorf("create dashboard poll seek index: %w", err)
	}
	if err := checkV4Index(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 4"); err != nil {
		return fmt.Errorf("set sqlite schema version 4: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit v3 to v4 sqlite migration: %w", err)
	}
	return nil
}

func checkV4Index(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) error {
	const index = "idx_polls_target_run_started_at"
	var valid bool
	if err := db.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1 FROM pragma_index_list('polls')
  WHERE name = ? AND partial = 0
    AND (SELECT group_concat(coalesce(name, ''), ',' ORDER BY seqno) FROM pragma_index_info(?))
      = 'target_id,app_run_id,started_at'
)`, index, index).Scan(&valid); err != nil {
		return fmt.Errorf("inspect v4 dashboard poll seek index: %w", err)
	}
	if !valid {
		return fmt.Errorf("unsupported v4 sqlite schema: polls index %s is missing or incompatible", index)
	}
	return nil
}
