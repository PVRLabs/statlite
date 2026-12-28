package overview

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/monitor"
	"github.com/pvrlabs/statlite/internal/storage"
)

var noon = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func database(t *testing.T) *storage.Store {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir()+"/history.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.RegisterTargets(t.Context(), []storage.TargetIdentity{{Name: "app", Type: "spring"}, {Name: "empty", Type: "spring"}}); err != nil {
		t.Fatal(err)
	}
	return s
}
func save(t *testing.T, s *storage.Store, at time.Time, r collector.CollectionResult) {
	t.Helper()
	r.TargetName = "app"
	r.PollStartedAt = at
	r.PollFinishedAt = at.Add(time.Second)
	if _, err := s.SaveCollectionResult(t.Context(), &r); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, s *storage.Store, at, cutoff time.Time) Row {
	t.Helper()
	v, err := Read(t.Context(), s, []string{"empty", "app"}, at, cutoff, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if v.Rows[0].Target != "empty" || v.Rows[0].Hours[23].Status != "gray" || v.Rows[1].Target != "app" {
		t.Fatal("missing or reordered targets")
	}
	return v.Rows[1]
}

func TestClassification(t *testing.T) {
	s := database(t)
	failure := collector.CollectorEvent{Type: "failure", Message: "timeout", Severity: "error"}
	restart := collector.CollectorEvent{Type: monitor.EventTypeRestartDetected, Message: "new process", Severity: "warning"}
	save(t, s, noon.Add(-4*time.Hour), collector.CollectionResult{Events: []collector.CollectorEvent{failure}})
	save(t, s, noon.Add(-3*time.Hour), collector.CollectionResult{DBHealthStatus: " down ", Events: []collector.CollectorEvent{failure, restart}})
	save(t, s, noon.Add(-2*time.Hour), collector.CollectionResult{Events: []collector.CollectorEvent{restart}})
	for i := range 60 {
		save(t, s, noon.Add(time.Duration(i-60)*time.Minute), collector.CollectionResult{Samples: []collector.MetricSample{{Key: "http_4xx_total", Kind: "counter", Value: float64(i)}}})
	}
	save(t, s, noon, collector.CollectionResult{})
	save(t, s, noon.Add(time.Second), collector.CollectionResult{HealthStatus: "UP"})
	save(t, s, noon.Add(2*time.Second), collector.CollectionResult{HealthStatus: "OUT_OF_SERVICE"})
	row := read(t, s, noon.In(time.FixedZone("offset", 19800)), time.Time{})
	for i, want := range []string{"gray", "yellow", "red", "yellow", "green", "gray"} {
		h := row.Hours[18+i]
		if h.Status != want || h.InProgress != (i == 5) || h.Start != noon.Add(time.Duration(i-5)*time.Hour) || h.End != h.Start.Add(time.Hour) {
			t.Fatalf("hour %d: %+v", i, h)
		}
	}
	if r := row.Hours[20].Reasons; !r.Dependency || !r.Collection || !r.Restart || !r.Missing {
		t.Fatal(r)
	}
	if h := read(t, s, noon.Add(time.Second), time.Time{}).Hours[23]; h.Status != "green" {
		t.Fatal(h)
	}
	if h := read(t, s, noon.Add(2*time.Second), time.Time{}).Hours[23]; h.Status != "red" || !h.Reasons.Application {
		t.Fatal(h)
	}
}

func TestCoverage(t *testing.T) {
	for _, tc := range []struct {
		skip    int
		gap     int
		missing bool
	}{{12, 1, false}, {13, 1, true}, {0, 2, true}, {0, 1, false}} {
		var e evidence
		for i := range 60 {
			if i%3 == 0 && i/3 < tc.skip || i >= 51 && i < 51+tc.gap && tc.skip == 0 {
				continue
			}
			e.add(noon.Add(time.Duration(i)*time.Minute), time.Minute)
		}
		if e.insufficient(noon, noon.Add(time.Hour), time.Minute) != tc.missing {
			t.Errorf("%+v: %+v", tc, e)
		}
	}
}

func counters(req, errors, duration float64) collector.CollectionResult {
	var r collector.CollectionResult
	for k, v := range map[string]float64{"http_requests_total": req, "http_5xx_total": errors, "http_request_time_total_seconds": duration} {
		if v >= 0 {
			r.Samples = append(r.Samples, collector.MetricSample{Key: k, Kind: "counter", Value: v})
		}
	}
	return r
}
func TestLaterPollAndWeightedValues(t *testing.T) {
	s := database(t)
	for _, p := range []struct {
		minute                int
		req, errors, duration float64
	}{
		{-31, 100, 1, 0}, {-30, 110, 2, 1}, {-1, 120, 2, 2}, {0, 121, 2, 12}, {1, 140, 4, 23}, {30, 150, 5, 24},
	} {
		save(t, s, noon.Add(time.Duration(p.minute)*time.Minute), counters(p.req, p.errors, p.duration))
	}
	row := read(t, s, noon.Add(30*time.Minute), time.Time{})
	last := row.LastHour
	if rate, ok := last.Errors.Value(); !ok || rate != .075 || !last.Errors.Extended || !last.Errors.Partial || last.Latency.Requests != 40 || last.Latency.Total != 23 {
		t.Fatal(last)
	}
	h := row.Hours[23]
	if avg, ok := h.Latency.Value(); !ok || avg != 22.0/30 || h.Reasons.Latency || h.Errors.Total != 3 || !h.Reasons.Errors {
		t.Fatal(h)
	}
	h = read(t, s, noon.Add(time.Minute), time.Time{}).Hours[23]
	if !h.Reasons.Latency || h.Latency.Requests != 20 || h.Latency.Total != 21 {
		t.Fatal(h)
	}
	h = read(t, s, noon.Add(time.Minute), noon).Hours[23]
	if h.Reasons.Latency || h.Latency.Requests != 19 || !h.Latency.Partial {
		t.Fatal(h)
	}
}
func TestIndependentBaselines(t *testing.T) {
	s := database(t)
	for i, r := range []collector.CollectionResult{
		counters(0, 0, 0), counters(0, 0, 0), counters(10, 1, -1), counters(20, -1, 15), counters(30, 3, 20), counters(1, 0, 0), counters(11, 1, 5),
	} {
		save(t, s, noon.Add(time.Duration(i)*time.Minute), r)
	}
	for i, want := range [][2]float64{{}, {}, {10, 0}, {10, 0}, {10, 10}, {10, 10}, {20, 20}} {
		h := read(t, s, noon.Add(time.Duration(i)*time.Minute), time.Time{}).Hours[23]
		if h.Errors.Requests != want[0] || h.Latency.Requests != want[1] || h.Reasons.Restart {
			t.Fatalf("%d: %+v", i, h)
		}
		if _, ok := h.Latency.Value(); ok != (want[1] > 0) {
			t.Fatal(h)
		}
	}
	h := read(t, s, noon.Add(4*time.Minute), noon.Add(3*time.Minute)).Hours[23]
	if h.Errors.Requests != 0 || h.Latency.Requests != 10 {
		t.Fatal(h)
	}
}
func TestRunChangeAndPressure(t *testing.T) {
	s := database(t)
	for i := range 3 {
		r := counters(float64(i*20), float64(i), float64(i*20))
		run := noon.Add(time.Duration(min(i, 1)-10) * time.Hour)
		r.ProcessStartTime = &run
		for k, v := range map[string]float64{"host_cpu_usage": .9, "host_memory_used_bytes": 9, "host_memory_total_bytes": 10, "host_disk_used_bytes": 90, "host_disk_total_bytes": 100} {
			r.Samples = append(r.Samples, collector.MetricSample{Key: k, Kind: "gauge", Value: v})
		}
		save(t, s, noon.Add(time.Duration(i-1)*time.Minute), r)
	}
	h := read(t, s, noon, time.Time{}).Hours[23]
	if h.Status != "yellow" || !h.Reasons.CPU || !h.Reasons.Memory || !h.Reasons.Disk || h.Reasons.Restart || h.Reasons.Errors || h.Latency.Requests != 0 {
		t.Fatal(h)
	}
	h = read(t, s, noon.Add(time.Minute), time.Time{}).Hours[23]
	if h.Latency.Requests != 20 || h.Reasons.Latency || h.Errors.Total != 1 {
		t.Fatal(h)
	}
}

func TestCompleteHourAndGap(t *testing.T) {
	s := database(t)
	for i := -1; i < 60; i++ {
		save(t, s, noon.Add(time.Duration(i)*time.Minute), counters(float64(i+1), 0, float64(i+1)))
	}
	row := read(t, s, noon.Add(time.Hour), time.Time{})
	if h := row.Hours[22]; h.Status != "green" || h.Errors.Partial || h.Latency.Partial || h.Errors.Requests != 60 || h.Metrics != row.LastHour {
		t.Fatal(h)
	}
	highCPU := collector.CollectionResult{Samples: []collector.MetricSample{{Key: "host_cpu_usage", Kind: "gauge", Value: .99}}}
	save(t, s, noon.Add(time.Hour), highCPU)
	save(t, s, noon.Add(time.Hour+2*time.Minute), highCPU)
	if h := read(t, s, noon.Add(time.Hour+2*time.Minute), time.Time{}).Hours[23]; h.Status != "green" {
		t.Fatal(h)
	}
}

func TestOldestBaselineAndRetention(t *testing.T) {
	s := database(t)
	start := noon.Add(-23 * time.Hour)
	save(t, s, start.Add(-10*time.Minute), counters(100, 10, 10))
	save(t, s, start, counters(120, 11, 12))
	h := read(t, s, noon, time.Time{}).Hours[0]
	if h.Status != "yellow" || !h.Errors.Extended || !h.Errors.Partial || h.Errors.Requests != 20 || !h.Reasons.Missing {
		t.Fatal(h)
	}
	h = read(t, s, noon, start).Hours[0]
	if h.Status != "gray" || h.Errors.Requests != 0 {
		t.Fatal(h)
	}
}

func TestNonFiniteRatios(t *testing.T) {
	for _, r := range []Ratio{
		{Requests: math.Inf(1), Total: 1},
		{Requests: 1, Total: math.NaN()},
		{Requests: .5, Total: math.MaxFloat64},
	} {
		if v, ok := r.Value(); ok || v != 0 {
			t.Errorf("invalid ratio returned %g, %v", v, ok)
		}
	}
	for _, tc := range []struct {
		name               string
		requests, duration float64
		errorsAvailable    bool
	}{
		{"duration overflow", 20, math.MaxFloat64, true},
		{"request overflow", math.MaxFloat64, 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := database(t)
			for i, r := range []collector.CollectionResult{
				counters(0, 0, 0), counters(tc.requests, 0, tc.duration),
				counters(0, 0, 0), counters(tc.requests, 0, tc.duration),
				counters(0, 0, 0), counters(10, 0, 1),
			} {
				save(t, s, noon.Add(time.Duration(i)*time.Minute), r)
			}
			row := read(t, s, noon.Add(6*time.Minute), time.Time{})
			if _, err := json.Marshal(row); err != nil {
				t.Fatal(err)
			}
			for _, m := range []Metrics{row.LastHour, row.Hours[23].Metrics} {
				if _, ok := m.Errors.Value(); ok != tc.errorsAvailable || m.Latency != (Ratio{}) {
					t.Fatal(m)
				}
			}
			if row.Hours[23].Reasons.Latency {
				t.Fatal("overflow produced latency warning")
			}
		})
	}
}
