package collector

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

func axumTuple(route, method, status string, count, duration int) string {
	labels := fmt.Sprintf("endpoint=%q,method=%q,status=%q", route, method, status)
	return fmt.Sprintf("axum_http_requests_total{%s} %d\n"+
		"axum_http_requests_duration_seconds_count{%s} %d\n"+
		"axum_http_requests_duration_seconds_sum{%s} %d\n", labels, count, labels, duration, labels, duration)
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
