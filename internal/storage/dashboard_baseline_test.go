package storage

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type dashboardBaselineReads struct {
	seriesQuerier
	args          [][]any
	sampleReads   int
	selectedQuery string
	selectedArgs  []any
}

func (q *dashboardBaselineReads) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "ms.unit") {
		q.sampleReads++
		if strings.Contains(query, "p.id IN (") {
			q.selectedQuery = query
			q.selectedArgs = args
		}
	}
	return q.seriesQuerier.QueryContext(ctx, query, args...)
}

func (q *dashboardBaselineReads) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if strings.Contains(query, "AND ms.metric_key = ?") {
		q.args = append(q.args, append([]any(nil), args...))
	}
	return q.seriesQuerier.QueryRowContext(ctx, query, args...)
}

func TestDashboardLatestReusesPreWindowBaseline(t *testing.T) {
	for _, scenario := range []string{"mixed_baselines", "restart", "all_counters_absent", "one_timestamp"} {
		t.Run(scenario, func(t *testing.T) {
			s := openTestStore(t)
			defer s.Close()
			start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
			latest := start.Add(4 * time.Minute)
			if scenario == "one_timestamp" {
				latest = start
			}
			polls := []struct {
				at     time.Time
				values map[string]float64
			}{
				{start.Add(-time.Hour), map[string]float64{"http_requests_total": 100, "http_request_time_total_seconds": 10, "http_404_total": 3, "http_4xx_total": 5}},
				{start, map[string]float64{"http_requests_total": 110, "http_request_time_total_seconds": 11}},
				{start.Add(time.Minute), map[string]float64{"http_requests_total": 120, "http_request_time_total_seconds": 12, "http_404_total": 7}},
				{latest, map[string]float64{"http_requests_total": 140, "http_request_time_total_seconds": 14, "http_404_total": 9, "http_4xx_total": 8}},
			}
			var run *int64
			if scenario == "restart" {
				id, err := s.EnsureAppRun(t.Context(), "app", &start, start)
				if err != nil {
					t.Fatal(err)
				}
				run = &id
			}
			for i, p := range polls {
				if scenario == "one_timestamp" && i > 0 {
					p.at = start
				}
				if scenario == "all_counters_absent" {
					p.values = map[string]float64{}
				}
				p.values["process_cpu_usage"] = 0.1
				pollRun := run
				if i == 0 {
					pollRun = nil
				}
				dashboardTestPoll(t, s, int64(i+1), p.at, pollRun, p.values)
			}
			want, err := s.Series(t.Context(), "app", start, latest.Add(time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			tx, err := s.db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			q := &dashboardBaselineReads{seriesQuerier: tx}
			got, err := s.dashboardSeries(t.Context(), q, "app", start, latest.Add(time.Minute), DashboardQuery{Bucket: 30 * time.Minute}, false)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.LatestPoint, want.LatestPoint) {
				t.Fatalf("latest differs: got %+v want %+v", got.LatestPoint, want.LatestPoint)
			}
			if scenario == "mixed_baselines" && (*got.LatestPoint.Requests != 20 || *got.LatestPoint.HTTP404 != 2 || *got.LatestPoint.HTTP4xx != 3 || got.LatestPoint.HTTP5xx != nil) {
				t.Fatal("latest did not combine in-window, pre-window, and absent counter baselines")
			}
			wantLookups := 8
			switch scenario {
			case "one_timestamp":
				wantLookups = 4
			case "all_counters_absent":
				wantLookups = 0
			}
			if len(q.args) != wantLookups {
				t.Fatalf("baseline lookups=%d, want %d", len(q.args), wantLookups)
			}
			for _, args := range q.args {
				switch len(args) {
				case 4:
					if args[1] != formatSortableTime(start) {
						t.Fatalf("unexpected initial baseline: %v", args)
					}
				case 5:
					if args[1] != formatSortableTime(latest) || args[4] != formatSortableTime(start) {
						t.Fatalf("native latest baseline escaped the requested window: %v", args)
					}
				default:
					t.Fatalf("unexpected baseline arguments: %v", args)
				}
			}
		})
	}
}

func TestDashboardThirtyDaysWithFailedPollsStaysSampled(t *testing.T) {
	s := openTestStore(t)
	defer s.Close()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	run, err := s.EnsureAppRun(t.Context(), "app", &start, start)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const buckets = 30 * 12
	for bucket := 0; bucket < buckets; bucket++ {
		for i, offset := range []time.Duration{0, 30 * time.Second, time.Hour, 2*time.Hour - time.Minute, 2*time.Hour - 30*time.Second} {
			id := bucket*5 + i + 1
			stamp := formatSortableTime(start.Add(time.Duration(bucket)*2*time.Hour + offset))
			var pollRun any = run
			status := "ok"
			if i == 1 || i == 3 {
				pollRun, status = nil, "error"
			}
			if _, err := tx.Exec(`INSERT INTO polls(id,target_id,app_run_id,started_at,finished_at,status) VALUES(?,1,?,?,?,?)`, id, pollRun, stamp, stamp, status); err != nil {
				t.Fatal(err)
			}
			if status == "ok" {
				if _, err := tx.Exec(`INSERT INTO metric_samples(poll_id,metric_key,metric_kind,value) VALUES(?,'http_requests_total','counter',?)`, id, id); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	end := start.Add(30 * 24 * time.Hour)
	ids, err := dashboardPollIDs(t.Context(), s.db, "app", start, end, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 4*buckets {
		t.Fatalf("selected %d IDs, want %d including failed polls", len(ids), 4*buckets)
	}
	got, err := s.DashboardSeries(t.Context(), "app", start, end, DashboardQuery{Bucket: 2 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Points) != 2*buckets {
		t.Fatalf("loaded %d points; selection must not fall back to all %d successful polls", len(got.Points), 3*buckets)
	}
}

func TestDashboardSeriesCounterBaselineDemand(t *testing.T) {
	const requests = "http_requests_total"
	const latency = "http_request_time_total_seconds"
	const notFound = "http_404_total"
	const clientErrors = "http_4xx_total"
	const serverErrors = "http_5xx_total"
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	const bucket = 6 * time.Hour
	for _, tc := range []struct {
		name           string
		polls          []map[string]float64 // Starts one minute before the request.
		before, within []string
	}{
		{
			name: "unsupported counters",
			polls: []map[string]float64{
				{requests: 100},
				{"process_cpu_usage": 0.1},
				{"process_cpu_usage": 0.2},
			},
		},
		{
			name: "partially available and sparse samples",
			polls: []map[string]float64{
				{requests: 100, latency: 10, notFound: 5, serverErrors: 2},
				{requests: 110, notFound: 7},
				{requests: 120, latency: 12, clientErrors: 5},
				{requests: 130, latency: 13, serverErrors: 5},
				nil, // The last selected poll has no metrics. Native latest is the prior poll.
			},
			before: []string{requests, notFound, serverErrors},
			within: []string{requests, serverErrors, latency},
		},
		{
			name: "late introduced counter",
			polls: []map[string]float64{
				{requests: 100},
				{requests: 110},
				{requests: 120, clientErrors: 3},
				{requests: 130, clientErrors: 8},
				{requests: 140, clientErrors: 10},
			},
			before: []string{requests, clientErrors},
			within: []string{requests, clientErrors},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openTestStore(t)
			defer s.Close()
			for i, samples := range tc.polls {
				offset := time.Duration(i-1) * time.Minute
				if tc.name == "late introduced counter" && i >= 3 {
					offset += bucket
				}
				dashboardTestPoll(t, s, int64(i+1), start.Add(offset), nil, samples)
			}
			end := start.Add(2 * bucket)
			ids, err := dashboardPollIDs(t.Context(), s.db, "app", start, end, bucket)
			if err != nil {
				t.Fatal(err)
			}
			tx, err := s.db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			want, err := seriesForPolls(t.Context(), tx, "app", start, end, ids, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			raw, err := s.Series(t.Context(), "app", start, end)
			if err != nil {
				t.Fatal(err)
			}
			want.LatestPoint, want.CurrentHostDisk, want.FirstPollID = raw.LatestPoint, raw.CurrentHostDisk, raw.FirstPollID

			q := &dashboardBaselineReads{seriesQuerier: s.db}
			got, err := s.dashboardSeries(t.Context(), q, "app", start, end, DashboardQuery{Bucket: bucket}, false)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("dashboard sampled or native series differs from eager baselines: got %+v, want %+v", got, want)
			}
			var wantLookups []string
			for _, key := range tc.within {
				wantLookups = append(wantLookups, formatSortableTime(raw.LatestPoint.Timestamp)+"/"+key)
			}
			for _, key := range tc.before {
				wantLookups = append(wantLookups, formatSortableTime(start)+"/"+key)
			}
			lookups := make([]string, 0, len(q.args))
			for _, args := range q.args {
				lookups = append(lookups, args[1].(string)+"/"+args[2].(string))
			}
			slices.Sort(lookups)
			slices.Sort(wantLookups)
			if !slices.Equal(lookups, wantLookups) {
				t.Fatalf("baseline lookups = %v, want %v", lookups, wantLookups)
			}
			if q.sampleReads != 2 {
				t.Fatalf("sample reads = %d, want one selected read and one native latest read", q.sampleReads)
			}
			details := explainSelectedSeries(t, s, q)
			if !strings.Contains(details, "SEARCH p USING INTEGER PRIMARY KEY") ||
				!strings.Contains(details, "SEARCH ms USING INDEX idx_metric_samples_poll_id") {
				t.Fatalf("selected samples did not use poll rowids and the metric sample index:\n%s", details)
			}
		})
	}
}

func explainSelectedSeries(t *testing.T, s *Store, q *dashboardBaselineReads) string {
	t.Helper()
	rows, err := s.db.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+q.selectedQuery, q.selectedArgs...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "\n")
}

func TestSelectedSeriesPlansAndChronology(t *testing.T) {
	s := openTestStore(t)
	defer s.Close()
	ctx := t.Context()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	dashboardTestPoll(t, s, 100, start.Add(-time.Minute), nil, map[string]float64{"http_requests_total": 1})
	dashboardTestPoll(t, s, 200, start, nil, map[string]float64{"http_requests_total": 5})
	dashboardTestPoll(t, s, 10, start.Add(time.Minute), nil, map[string]float64{"http_requests_total": 9, "http_404_total": 5})
	dashboardTestPoll(t, s, 20, start.Add(time.Minute), nil, map[string]float64{"http_requests_total": 15, "http_404_total": 7, "http_5xx_total": 20})
	if _, err := s.db.ExecContext(ctx, `INSERT INTO metric_samples(poll_id,metric_key,metric_kind,value)
VALUES (100,'http_requests_total','counter',3), (10,'http_requests_total','counter',12), (20,'http_5xx_total','gauge',21)`); err != nil {
		t.Fatal(err)
	}

	publicIDs, err := publicPollIDs(ctx, s.db, "app", start, end)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	public := &dashboardBaselineReads{seriesQuerier: tx}
	series, err := seriesForPolls(ctx, public, "app", start, end, publicIDs, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Points) != 3 || series.Points[0].PollID != 200 ||
		series.Points[0].RequestStartMS != start.Add(-time.Minute).UnixMilli() ||
		series.Points[1].RequestStartMS != start.UnixMilli() ||
		series.Points[0].Requests == nil || *series.Points[0].Requests != 2 ||
		series.Points[1].Requests == nil || *series.Points[1].Requests != 7 ||
		series.Points[2].Requests == nil || *series.Points[2].Requests != 3 || series.Points[2].HTTP5xx != nil ||
		series.Points[1].HTTP404 != nil || series.Points[2].HTTP404 == nil || *series.Points[2].HTTP404 != 2 {
		t.Fatalf("public series lost timestamp order or duplicate-sample precedence: %+v", series.Points)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(public.args) != 2 || public.args[0][2] != "http_requests_total" || public.args[1][2] != "http_404_total" {
		t.Fatalf("expected one baseline lookup for each counter used, got %v", public.args)
	}
	plan := explainSelectedSeries(t, s, public)
	if !strings.Contains(plan, "idx_polls_target_started_at") ||
		!strings.Contains(plan, "idx_metric_samples_poll_id") || strings.Contains(plan, "TEMP B-TREE") {
		t.Fatalf("public series should use a range scan without sorting:\n%s", plan)
	}

	raw, err := s.Series(ctx, "app", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(raw, series) {
		t.Fatalf("raw and public reads disagree on duplicate samples: raw %+v, public %+v", raw, series)
	}

	// Include both tied polls in the sparse reader's bounded buffer.
	selected, err := loadDashboardPolls(ctx, s.db, "app", start, end, publicIDs)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 3 || selected[0].pollID != 200 || selected[1].pollID != 10 || selected[2].pollID != 20 {
		t.Fatalf("selected polls lost timestamp or poll ID tie order: %+v", selected)
	}

	dashboard := &dashboardBaselineReads{seriesQuerier: s.db}
	sampled, err := s.dashboardSeries(ctx, dashboard, "app", start, end, DashboardQuery{Bucket: 6 * time.Hour}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(sampled.Points) != 2 || sampled.Points[0].PollID != 200 ||
		sampled.Points[1].Requests == nil || *sampled.Points[1].Requests != 10 ||
		!reflect.DeepEqual(sampled.LatestPoint, series.LatestPoint) {
		t.Fatalf("sampled series lost chronological or native latest semantics: %+v", sampled)
	}
	plan = explainSelectedSeries(t, s, dashboard)
	if strings.Contains(plan, "TEMP B-TREE") {
		t.Fatalf("selected dashboard samples should use poll and sample IDs without sorting:\n%s", plan)
	}
	for _, args := range dashboard.args {
		if args[2] == "http_5xx_total" {
			t.Fatal("a counter overwritten by a gauge should not demand a baseline")
		}
	}
}
