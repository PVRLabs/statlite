//go:build integration

package storage

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestDashboardSeriesSelectionCapFallback(t *testing.T) {
	s := openTestStore(t)
	defer s.Close()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i < dashboardPollLimit; i++ {
		stamp := formatSortableTime(start.Add(time.Duration(i) * time.Second))
		// Two endpoints per run exercise the endpoint cap, not just map size.
		run := i/2 + 1
		if i%2 == 0 {
			if _, err := tx.Exec(`INSERT INTO app_runs(id,target_id,first_seen_at,last_seen_at) VALUES(?,1,?,?)`, run, stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO polls(id,target_id,app_run_id,started_at,finished_at,status) VALUES(?,1,?,?,?,'ok')`, i+1, run, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO metric_samples(poll_id,metric_key,metric_kind,value) VALUES(?,'http_requests_total','counter',?)`, i+1, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	end := start.Add(2 * time.Hour)
	ids, err := dashboardPollIDs(t.Context(), s.db, "app", start, end, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != dashboardPollLimit {
		t.Fatalf("ids=%d, want cap", len(ids))
	}
	// Replacing the last endpoint of an existing pair does not consume a slot.
	run := int64(dashboardPollLimit / 2)
	dashboardTestPoll(t, s, dashboardPollLimit+1, start.Add(dashboardPollLimit*time.Second), &run, map[string]float64{"http_requests_total": 901})
	ids, err = dashboardPollIDs(t.Context(), s.db, "app", start, end, 30*time.Minute)
	if err != nil || len(ids) != dashboardPollLimit || !slices.Contains(ids, int64(dashboardPollLimit+1)) {
		t.Fatalf("replacement: ids=%d err=%v", len(ids), err)
	}
	if _, err := s.DashboardSeries(t.Context(), "app", start, end, DashboardQuery{Bucket: 30 * time.Minute}); err != nil {
		t.Fatalf("query at selected-ID cap: %v", err)
	}
	// A new null-run group exceeds the bound and triggers streaming aggregation.
	dashboardTestPoll(t, s, dashboardPollLimit+2, start.Add((dashboardPollLimit+1)*time.Second), nil, map[string]float64{"http_requests_total": 902})
	ids, err = dashboardPollIDs(t.Context(), s.db, "app", start, end, 30*time.Minute)
	if err != nil || ids != nil {
		t.Fatalf("expected fallback, ids=%v err=%v", ids, err)
	}
	want, err := s.Series(t.Context(), "app", start, end)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.DashboardSeries(t.Context(), "app", start, end, DashboardQuery{Bucket: 30 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if cap(got.Points) > 8 || !reflect.DeepEqual(got, AggregateSeries(want, 30*time.Minute)) {
		t.Fatal("fallback must retain only buckets and match aggregated raw series")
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
