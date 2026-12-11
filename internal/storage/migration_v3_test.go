package storage

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestV3IndexMigrationRetriesAfterDiskFull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v3.sqlite")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	exec := func(query string) {
		t.Helper()
		if _, err := store.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec("DROP INDEX idx_polls_target_run_started_at")
	exec("PRAGMA user_version = 3")
	exec("VACUUM")
	var pages int
	if err := store.db.QueryRow("PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	// Cap this connection at its current size. Creating the index needs a page.
	var cap int
	if err := store.db.QueryRow("PRAGMA max_page_count = " + fmt.Sprint(pages)).Scan(&cap); err != nil {
		t.Fatal(err)
	}
	if err := migrateV3ToV4(t.Context(), store.db); err == nil {
		t.Fatal("expected the index migration to fail when the database cannot grow")
	}
	var version, count int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 3 {
		t.Fatalf("schema version after failure = %d, error %v", version, err)
	}
	const indexCount = "SELECT count(*) FROM sqlite_schema WHERE type='index' AND name='idx_polls_target_run_started_at'"
	if err := store.db.QueryRow(indexCount).Scan(&count); err != nil || count != 0 {
		t.Fatalf("index count after failure = %d, error %v", count, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if err := reopened.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != currentSchemaVersion {
		t.Fatalf("schema version after retry = %d, error %v", version, err)
	}
	if err := reopened.db.QueryRow(indexCount).Scan(&count); err != nil || count != 1 {
		t.Fatalf("index count after retry = %d, error %v", count, err)
	}
}

func TestOpenRejectsV4WithoutRequiredIndex(t *testing.T) {
	for _, tc := range []struct{ name, replacement string }{
		{"missing", ""},
		{"partial", "CREATE INDEX idx_polls_target_run_started_at ON polls(target_id, app_run_id, started_at) WHERE app_run_id IS NOT NULL"},
		{"wrong columns", "CREATE INDEX idx_polls_target_run_started_at ON polls(target_id, started_at)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "v4.sqlite")
			store, err := Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if _, err := store.db.Exec("DROP INDEX idx_polls_target_run_started_at"); err != nil {
				t.Fatal(err)
			}
			if tc.replacement != "" {
				if _, err := store.db.Exec(tc.replacement); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(t.Context(), path)
			if err == nil {
				reopened.Close()
				t.Fatal("Open succeeded with an invalid dashboard poll seek index")
			}
			if !strings.Contains(err.Error(), "polls index idx_polls_target_run_started_at is missing or incompatible") {
				t.Fatalf("Open returned an unexpected error: %v", err)
			}
		})
	}
}
