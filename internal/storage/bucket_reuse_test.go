package storage

import (
	"database/sql"
	"reflect"
	"testing"
	"time"
)

// Each half-hour bucket has two polls with distinct values across buckets.
func bucketTestStore(t testing.TB, n int) (*Store, time.Time, time.Time, int64) {
	s := openTestStore(t)
	t.Cleanup(func() { s.Close() })
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	run, err := s.EnsureAppRun(t.Context(), "app", &start, start)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]float64{
		"http_requests_total": 0, "http_request_time_total_seconds": 0,
		"http_404_total": 0, "http_4xx_total": 0, "http_5xx_total": 0,
	}
	dashboardTestPoll(t, s, 1, start.Add(-time.Second), &run, m)
	for i := 0; i < n*2; i++ {
		x := float64(i/2 + 1)
		m["http_requests_total"] += 100 + 5*x
		m["http_request_time_total_seconds"] += (100 + 5*x) * x
		m["http_404_total"] += x
		m["http_4xx_total"] += 2 * x
		m["http_5xx_total"] += 3 * x
		m["runtime_heap_used_bytes"] = 10 * x
		m["process_cpu_usage"] = x / 100
		m["host_cpu_usage"] = x / 200
		m["host_memory_used_bytes"] = 2 * x
		m["host_memory_total_bytes"] = 300 + x
		m["host_disk_used_bytes"] = 3 * x
		m["host_disk_total_bytes"] = 400 + x
		dashboardTestPoll(t, s, int64(i+2), start.Add(time.Duration(i)*15*time.Minute), &run, m)
	}
	return s, start, start.Add(time.Duration(n) * 30 * time.Minute), run
}

func BenchmarkStreamDashboardBuckets(b *testing.B) {
	s, start, end, _ := bucketTestStore(b, 60)
	tx, err := s.db.BeginTx(b.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	for b.Loop() {
		v, err := streamDashboardBuckets(b.Context(), tx, "app", start, end, DashboardQuery{Bucket: 30 * time.Minute})
		if err != nil {
			b.Fatal(err)
		}
		if len(v.Points) != 60 {
			b.Fatalf("got %d buckets, want 60", len(v.Points))
		}
	}
}

func TestBucketResultsSurviveAccumulatorReset(t *testing.T) {
	s, start, end, run := bucketTestStore(t, 6)
	raw, err := s.Series(t.Context(), "app", start, end)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	streamed, err := streamDashboardBuckets(t.Context(), tx, "app", start, end, DashboardQuery{Bucket: 30 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	agg := AggregateSeries(raw, 30*time.Minute)
	// Preserve the same grouping for the public one-minute slots.
	for i := range raw.Points {
		raw.Points[i].Timestamp = start.Add(time.Duration(i) * 30 * time.Second)
	}
	public := GroupPublicMetrics(raw)
	if len(agg.Points) != 6 || len(streamed.Points) != 6 || len(public.Points) != 6 {
		t.Fatalf("want six buckets, got aggregate=%d streamed=%d public=%d", len(agg.Points), len(streamed.Points), len(public.Points))
	}
	// Check every pointer-backed result after all resets against independent values.
	for i := range 6 {
		x := float64(i + 1)
		requests := 200 + 10*x
		want := SeriesPoint{
			Timestamp: start.Add(time.Duration(i) * 30 * time.Minute), AppRunID: &run,
			Requests: f64(requests), HTTP404: f64(2 * x), HTTP4xx: f64(4 * x), HTTP5xx: f64(6 * x),
			AverageLatencySeconds: f64(x), HeapUsedBytes: f64(10 * x), ProcessCPUUsage: f64(x / 100),
			HostCPUUsage: f64(x / 200), HostMemoryUsedBytes: f64(2 * x), HostMemoryTotalBytes: f64(300 + x),
			HostMemoryUsage: f64(2 * x / (300 + x)), HostDiskUsedBytes: f64(3 * x),
			HostDiskTotalBytes: f64(400 + x), HostDiskUsage: f64(3 * x / (400 + x)),
		}
		if !reflect.DeepEqual(agg.Points[i], want) {
			t.Errorf("aggregate bucket %d changed: %+v", i, agg.Points[i])
		}
		if !reflect.DeepEqual(streamed.Points[i], want) {
			t.Errorf("streamed bucket %d changed: %+v", i, streamed.Points[i])
		}
		wantPublic := PublicMetricPoint{
			Timestamp: start.Add(time.Duration(i) * time.Minute), Requests: want.Requests,
			HTTP4xx: want.HTTP4xx, HTTP5xx: want.HTTP5xx, HTTP5xxRate: f64(6 * x / requests),
			AverageLatencySeconds: want.AverageLatencySeconds, LatencyRequests: f64(requests),
			ProcessCPUCores: want.ProcessCPUUsage, RuntimeMemoryBytes: want.HeapUsedBytes,
			HostCPUUsage: want.HostCPUUsage, HostMemoryUsage: want.HostMemoryUsage, HostDiskUsage: want.HostDiskUsage,
		}
		if !reflect.DeepEqual(public.Points[i], wantPublic) {
			t.Errorf("public bucket %d changed: %+v", i, public.Points[i])
		}
	}
}

func TestBucketResetClearsMissingMetrics(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	s := &Series{Start: start}
	for i := range 8 {
		p := SeriesPoint{Timestamp: start.Add(time.Duration(i) * 30 * time.Second), Requests: f64(1)}
		if i == 0 {
			p.HTTP5xx = f64(1)
			p.publicCoverage.paired5xx = true
			p.HostDiskUsage = f64(.5)
			p.AverageLatencySeconds = f64(1)
			p.LatencyExtended = true
			p.RequestsExtended = true
			p.ErrorsExtended = true
			p.requestsSpan = 90000
			p.errorsSpan = 90000
		}
		if i == 1 {
			p.HTTP5xx = f64(0)
			p.publicCoverage.paired5xx = true
		}
		s.Points = append(s.Points, p)
	}
	a := AggregateSeries(s, time.Minute)
	u := GroupPublicMetrics(s)
	if len(a.Points) != 4 || len(u.Points) != 4 {
		t.Fatal("expected four dashboard and public buckets")
	}
	for i, p := range a.Points {
		first := i == 0
		if first != p.RequestsExtended || first != p.ErrorsExtended || first != p.LatencyExtended ||
			first != (p.HTTP5xx != nil) || first != (p.HostDiskUsage != nil) ||
			first != (u.Points[i].HTTP5xx != nil) || first != (u.Points[i].HostDiskUsage != nil) {
			t.Fatalf("stale or missing metrics in bucket %d", i)
		}
	}
}

func TestStreamBucketResetClearsMissingMetrics(t *testing.T) {
	s, start, end, _ := bucketTestStore(t, 6)
	// Keep the baseline and first pair intact, then omit HTTP and disk samples.
	_, err := s.db.Exec(`DELETE FROM metric_samples
WHERE poll_id > 3 AND (metric_key GLOB 'http_*' OR metric_key GLOB 'host_disk_*')`)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	v, err := streamDashboardBuckets(t.Context(), tx, "app", start, end, DashboardQuery{Bucket: 30 * time.Minute, PollInterval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Points) != 6 {
		t.Fatalf("got %d streamed buckets, want 6", len(v.Points))
	}
	for i, p := range v.Points {
		first := i == 0
		if first != (p.HTTP5xx != nil) || first != (p.HostDiskUsage != nil) ||
			first != p.ErrorsExtended || first != p.RequestsExtended || first != p.LatencyExtended {
			t.Fatalf("stale or missing metrics in streamed bucket %d: %+v", i, p)
		}
	}
}
