package collector

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

func axumTuple(route, method, status string, count, duration int) string {
	return axumTupleWithSum(route, method, status, count, duration, duration)
}

func axumTupleWithSum(route, method, status string, count, durationCount, sum int) string {
	labels := fmt.Sprintf("endpoint=%q,method=%q,status=%q", route, method, status)
	return fmt.Sprintf("axum_http_requests_total{%s} %d\n"+
		"axum_http_requests_duration_seconds_count{%s} %d\n"+
		"axum_http_requests_duration_seconds_sum{%s} %d\n", labels, count, labels, durationCount, labels, sum)
}

func TestAxumProfileValidation(t *testing.T) {
	selected := axumTuple("/item/{id}", "GET", "200", 2, 2) +
		axumTuple("__unmatched__", "", "404", 1, 1)
	var excess strings.Builder
	for i := range maxPrometheusHTTPTuples + 1 {
		excess.WriteString(axumTuple(fmt.Sprintf("/item/%d", i), "GET", "200", 1, 1))
	}
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"default family", selected, true},
		{"wrong exporter", strings.ReplaceAll(selected, "axum_", "actix_"), false},
		{"wrong label", strings.ReplaceAll(selected, "endpoint=", "path="), false},
		{"missing method", strings.ReplaceAll(selected, `method="",`, `extra="",`), false},
		{"unbounded method", axumTuple("/item/{id}", "CUSTOM", "200", 1, 1), false},
		{"invalid route", axumTuple("/item/3?query=4", "GET", "200", 1, 1), false},
		{"oversized route", axumTuple("/"+strings.Repeat("a", 1024), "GET", "200", 1, 1), false},
		{"grouped status", axumTuple("/item/{id}", "GET", "2xx", 1, 1), false},
		{"scrape exclusion", selected + axumTuple("/metrics", "GET", "200", 1, 1), false},
		{"tuple limit", excess.String(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
			if err != nil {
				t.Fatal(err)
			}
			s, err := scrapeNativeHTTP(t.Context(), server.URL+"/metrics", client, axumProfile())
			if (err == nil) != tc.valid {
				t.Fatalf("scrape error = %v, expected valid = %v", err, tc.valid)
			}
			if tc.valid && (s.totals.requests != 3 || s.totals.clientErrors != 1 || s.totals.notFound != 1) {
				t.Fatalf("unexpected totals: %+v", s.totals)
			}
		})
	}
}

func TestAxumHTTPOnlyContinuity(t *testing.T) {
	ok := func(count, duration int) string { return axumTuple("/item/{id}", "GET", "200", count, duration) }
	failure := func(count int) string { return axumTuple("/item/{id}", "GET", "500", count, count) }
	missing := func(count int) string {
		return axumTuple("__unmatched__", "GET", "404", count, count)
	}
	polls := []struct {
		body            string
		breaks, latency bool
	}{
		{ok(3, 3), true, true},
		{ok(3, 3) + failure(1), true, true},
		{ok(4, 4) + failure(2), false, true},
		{ok(5, 4) + failure(2), false, false},
		{ok(6, 6) + failure(2), false, true},
		{ok(20, 20) + failure(1), true, true},
		{"", true, false},
		{ok(21, 21) + failure(1), true, true},
		{ok(21, 21) + failure(1) + missing(0), false, true},
		{ok(21, 21) + failure(1) + missing(1), false, true},
	}
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, <-bodies)
	}))
	defer server.Close()
	client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := NewAxumCollector("app", server.URL+"/metrics", client)
	for i, poll := range polls {
		bodies <- poll.body
		result, err := collector.Collect(t.Context())
		if err != nil || !result.TracksCounterContinuity || result.CounterContinuityBreak != poll.breaks {
			t.Fatalf("poll %d: result=%+v error=%v", i, result, err)
		}
		var latency bool
		for _, sample := range result.Samples {
			latency = latency || sample.Key == "http_request_time_total_seconds"
		}
		if latency != poll.latency {
			t.Errorf("poll %d: latency present = %v, want %v", i, latency, poll.latency)
		}
	}
}

func TestAxumDurationContinuity(t *testing.T) {
	bodies := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, <-bodies)
	}))
	defer server.Close()
	client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := NewAxumCollector("app", server.URL+"/metrics", client)
	for i, poll := range []struct {
		count, sum int
		latency    bool
	}{
		{3, 5, true},
		{3, 6, false}, // sum changed without a new request
		{4, 7, true},
		{5, 2, false}, // sum decreased while count grew
		{6, 3, true},
	} {
		bodies <- axumTupleWithSum("/item", "GET", "200", poll.count, poll.count, poll.sum)
		result, err := c.Collect(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if result.CounterContinuityBreak != (i == 0) {
			t.Fatalf("poll %d: request continuity break = %v, want %v", i, result.CounterContinuityBreak, i == 0)
		}
		assertSample(t, result, "http_requests_total", MetricKindCounter, float64(poll.count), "requests")
		if poll.latency {
			assertSample(t, result, "http_request_time_total_seconds", MetricKindCounter, float64(poll.sum), "seconds")
		} else {
			for _, sample := range result.Samples {
				if sample.Key == "http_request_time_total_seconds" {
					t.Fatalf("unexpected latency for %+v", poll)
				}
			}
		}
	}
}

func TestRustProcessIdentityAndFirstError(t *testing.T) {
	start := time.Now().Add(-time.Minute).Unix()
	for _, profile := range []nativeHTTPProfile{axumProfile(), actixProfile()} {
		t.Run(profile.source, func(t *testing.T) {
			ok := axumTuple("/item/{id}", "GET", "200", 1, 1)
			firstError := axumTuple("/item/{id}", "GET", "500", 1, 1)
			if profile.source == ActixMetricsSource {
				ok = strings.ReplaceAll(ok, "axum_", "actix_")
				firstError = strings.ReplaceAll(firstError, "axum_", "actix_")
			}
			process := func(start, cpu int64) string {
				return fmt.Sprintf("process_start_time_seconds %d\nprocess_cpu_seconds_total %d\n", start, cpu)
			}
			bodies := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, <-bodies)
			}))
			defer server.Close()
			client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
			if err != nil {
				t.Fatal(err)
			}
			c := &nativeHTTPCollector{targetName: "app", endpoint: server.URL + "/metrics", client: client, profile: profile}
			poll := func(body string, wantBreak, wantCPU bool, wantStart int64) {
				t.Helper()
				bodies <- body
				result, err := c.Collect(t.Context())
				if err != nil || result.CounterContinuityBreak != wantBreak || result.ProcessStartTime == nil ||
					result.ProcessStartTime.Unix() != wantStart {
					t.Fatalf("collection = %+v, error = %v", result, err)
				}
				hasCPU := false
				for _, sample := range result.Samples {
					if sample.Key == "process_cpu_usage" {
						hasCPU = true
						if sample.Unit != "cores" || sample.Value <= 0 {
							t.Fatalf("CPU sample = %+v", sample)
						}
					}
				}
				if hasCPU != wantCPU {
					t.Fatalf("CPU sample present = %v, want %v", hasCPU, wantCPU)
				}
			}
			poll(ok+process(start, 0), true, false, start)
			// Give the CPU delta a positive interval even if both polls start on
			// the same clock tick.
			c.process.at = c.process.at.Add(-time.Second)
			poll(ok+firstError+process(start, 1), false, true, start)
			poll(ok+firstError+process(start+10, 2), true, false, start+10)
		})
	}
}

func TestRustColdInspectionRequiresProcessOnlyPayload(t *testing.T) {
	for _, profile := range []nativeHTTPProfile{axumProfile(), actixProfile()} {
		for _, suffix := range []string{"", "_count", "_sum"} {
			name := "process only"
			if suffix != "" {
				name = "duration" + suffix + " without requests"
			}
			t.Run(profile.source+"/"+name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					fmt.Fprintln(w, "process_start_time_seconds 1700000000")
					if suffix != "" {
						fmt.Fprintf(w, "%s%s{endpoint=\"/item/{id}\",method=\"GET\",status=\"200\"} 1\n", profile.duration, suffix)
					}
				}))
				defer server.Close()
				client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
				if err != nil {
					t.Fatal(err)
				}
				caps, warnings, err := inspectNativeHTTP(t.Context(), server.URL+"/metrics", client, profile)
				if suffix == "" {
					if err != nil || len(caps) != 0 || len(warnings) != 1 {
						t.Fatalf("cold inspection: caps=%v warnings=%v err=%v", caps, warnings, err)
					}
				} else if !errors.Is(err, errNativeHTTPIncompatible) {
					t.Fatalf("expected incompatible exposition, got caps=%v warnings=%v err=%v", caps, warnings, err)
				}
			})
		}
	}
}
