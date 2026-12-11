package storage

import (
	"reflect"
	"testing"
	"time"
)

func TestDashboardPollSeeksMatchScan(t *testing.T) {
	s := openTestStore(t)
	defer s.Close()
	start := time.Date(2026, 9, 1, 5, 59, 58, 0, time.UTC)
	run, err := s.EnsureAppRun(t.Context(), "app", &start, start)
	if err != nil {
		t.Fatal(err)
	}
	for i, stamp := range []string{
		"2026-09-01T05:59:57Z",
		"2026-09-01T05:59:58",
		"2026-09-01T05:59:59.5Z",
		"2026-09-01T06:00:00",
		"2026-09-01T06:00:00",
		"2026-09-01T06:00:00+00:00",
		"2026-09-01T06:00:00.01Z",
		"2026-09-01T12:00:00Z",
		"2026-09-01T18:00:00",
		"2026-09-01T18:00:00Z",
	} {
		var runID *int64
		if i%3 != 0 {
			runID = &run
		}
		if _, err := s.db.Exec(`INSERT INTO polls(id,target_id,app_run_id,started_at,finished_at,status)
			VALUES(?,1,?,?,?,'error')`, 100-i, nullableInt64(runID), stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	// Run metadata intentionally disagrees with the actual poll window.
	if err := s.TouchAppRun(t.Context(), run, start.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, bucket := range []time.Duration{30 * time.Minute, 2 * time.Hour, 6 * time.Hour} {
		for _, end := range []time.Time{start.Add(2 * time.Second), start.Add(3 * time.Second), start.Truncate(bucket).Add(24 * time.Hour)} {
			got, err := dashboardPollIDs(t.Context(), s.db, "app", start, end, bucket)
			if err != nil {
				t.Fatal(err)
			}
			want, err := scanDashboardPollIDs(t.Context(), s.db, "app", start, end, bucket)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("bucket %v end %v got %v, scan %v", bucket, end, got, want)
			}
		}
	}
}

func TestDashboardPollSeeksFallBackAfterEmptyHistoricalRuns(t *testing.T) {
	s := openTestStore(t)
	defer s.Close()
	ctx := t.Context()
	const old = "2026-01-01T00:00:00"
	if _, err := s.db.ExecContext(ctx, `
WITH RECURSIVE runs(id) AS (VALUES (1) UNION ALL SELECT id+1 FROM runs WHERE id < ?)
INSERT INTO app_runs(id,target_id,first_seen_at,last_seen_at)
SELECT id,1,?,? FROM runs`, dashboardSeekLimit/2+1, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `
INSERT INTO polls(id,target_id,app_run_id,started_at,finished_at,status)
SELECT id,target_id,id,first_seen_at,last_seen_at,'ok' FROM app_runs`); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	run := int64(dashboardSeekLimit/2 + 1)
	const pollID = dashboardSeekLimit + 1
	dashboardTestPoll(t, s, pollID, start.Add(time.Minute), &run, nil)
	ids, err := dashboardPollIDs(ctx, s.db, "app", start, start.Add(time.Hour), 6*time.Hour)
	if err != nil || !reflect.DeepEqual(ids, []int64{pollID}) {
		t.Fatalf("fallback returned ids %v, error %v", ids, err)
	}
}
