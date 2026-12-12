package storage

import (
	"testing"
	"time"
)

func BenchmarkReadSeriesPolls(b *testing.B) {
	s := openTestStore(b)
	defer s.Close()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	values := make(map[string]float64)
	for i, key := range seriesMetricKeys[:10] {
		values[key] = float64(i)
	}
	for i := range 100 {
		dashboardTestPoll(b, s, int64(i+1), start.Add(time.Duration(i)*time.Second), nil, values)
	}
	for b.Loop() {
		err := readSeriesPolls(b.Context(), s.db, "app", start, start.Add(time.Hour), nil, false, func(pollSamples) error { return nil })
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDashboardSeriesFromPolls(b *testing.B) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	// Only matching polls reach the converter, even for a sparse selection.
	polls := make([]pollSamples, 4096)
	for i := range polls {
		polls[i] = pollSamples{pollID: int64(i + 1), timestamp: start.Add(time.Duration(i) * time.Second), samples: map[string]sampleValue{"host_cpu_usage": {kind: "gauge", value: 0.5}}}
	}
	for _, tc := range []struct {
		name    string
		matches int
	}{{"dense", 4096}, {"sparse", 1}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				dashboardSeriesFromPolls(polls[:tc.matches], start, start.Add(2*time.Hour), make(map[string]counterValue))
			}
		})
	}
}

func BenchmarkGroupPublicMetricsDenseHour(b *testing.B) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	series := &Series{Points: make([]SeriesPoint, 3600)}
	requests := 10.0
	for i := range series.Points {
		series.Points[i] = SeriesPoint{Timestamp: start.Add(time.Duration(i) * time.Second), Requests: &requests}
	}
	for b.Loop() {
		GroupPublicMetrics(series)
	}
}
