package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

func migrateV2ToV3(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin v2 to v3 sqlite migration: %w", err)
	}
	defer tx.Rollback()

	if err := checkV2Columns(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE polls ADD COLUMN process_start_time TEXT"); err != nil {
		return fmt.Errorf("migrate v2 sqlite schema to v3: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 3"); err != nil {
		return fmt.Errorf("set sqlite schema version 3: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit v2 to v3 sqlite migration: %w", err)
	}
	return nil
}

func checkV3Columns(ctx context.Context, db schemaQueryer) error {
	columns, err := tableColumns(ctx, db, "polls")
	if err != nil {
		return fmt.Errorf("inspect v3 polls table: %w", err)
	}
	if !slices.Contains(columns, "process_start_time") {
		return fmt.Errorf("unsupported v3 sqlite schema: polls.process_start_time is missing")
	}
	return nil
}
