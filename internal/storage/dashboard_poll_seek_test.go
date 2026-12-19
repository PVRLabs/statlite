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
