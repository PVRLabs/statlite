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

func symfonyPayload(requests, ok, bad, failed int, sum string) string {
	s := fmt.Sprintf("app_request_durations_histogram_seconds_count{action=\"all\"} %d\n", requests)
	if sum != "" {
		s += fmt.Sprintf("app_request_durations_histogram_seconds_sum{action=\"all\"} %s\n", sum)
	}
	for i, count := range []int{ok, -1, bad, failed} {
		if count >= 0 {
			s += fmt.Sprintf("app%s{action=\"all\"} %d\n", symfonyResponseFamilies[i], count)
		}
	}
	return s
}

func TestSymfonyGroupedContinuity(t *testing.T) {
	body := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, <-body)
	}))
	defer server.Close()
	client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := NewSymfonyCollector("app", server.URL, "app", client)
	for _, step := range []struct {
		name, payload             string
		broken                    bool
		requests, errors, latency float64 // -1 denotes omission.
	}{
		{"cold php_info", "php_info{version=\"8.4.28\"} 1\n", true, -1, -1, -1},
		{"lazy groups", symfonyPayload(2, 2, -1, -1, "1"), true, 2, 0, 1},
		{"still absent", symfonyPayload(3, 3, -1, -1, "2"), false, 3, 0, 2},
		{"responses ahead of histogram", symfonyPayload(3, 3, -1, 1, "2"), true, 3, 1, 2},
		{"settled first 500 is a baseline", symfonyPayload(4, 3, -1, 1, "3"), true, 4, 1, 3},
		{"group reset hidden by growing count", symfonyPayload(5, 5, -1, 0, "4"), true, 5, 0, 4},
		{"valid after reset", symfonyPayload(6, 5, -1, 1, "5"), false, 6, 1, 5},
		{"group disappearance", symfonyPayload(7, 7, -1, -1, "6"), true, 7, 0, 6},
		{"sum missing", symfonyPayload(8, 8, -1, -1, ""), false, 8, 0, -1},
		{"sum returns", symfonyPayload(9, 9, -1, -1, "8"), false, 9, 0, 8},
		{"sum changed without observations", symfonyPayload(9, 9, -1, -1, "9"), false, 9, 0, -1},
		{"duplicate group", symfonyPayload(10, 9, -1, 1, "9") + "app_http_5xx_responses_total{action=\"all\"} 1\n", true, 10, -1, 9},
		{"missing group in partial scrape", symfonyPayload(11, 9, -1, -1, "10"), true, 11, -1, 10},
		{"namespace and route isolation", symfonyPayload(12, 12, -1, -1, "11") +
			strings.ReplaceAll(symfonyPayload(14, 14, -1, -1, "8"), "app_", "other_") +
			strings.ReplaceAll(symfonyPayload(12, 12, -1, -1, "8"), `"all"`, `"GET-ok"`) +
			"app_http_requests_total{action=\"all\"} 99\n", true, 12, 0, 11},
	} {
		t.Run(step.name, func(t *testing.T) {
			body <- step.payload
			r, err := c.Collect(t.Context())
			if err != nil || r.CounterContinuityBreak != step.broken {
				t.Fatalf("result=%+v error=%v", r, err)
			}
			values := map[string]float64{"http_requests_total": -1, "http_5xx_total": -1, "http_request_time_total_seconds": -1}
			for _, sample := range r.Samples {
				if sample.Key == "http_404_total" {
					t.Fatal("Artprima cannot identify exact 404")
				}
				values[sample.Key] = sample.Value
			}
			if values["http_requests_total"] != step.requests || values["http_5xx_total"] != step.errors ||
				values["http_request_time_total_seconds"] != step.latency {
				t.Fatalf("samples=%v", values)
			}
		})
	}
}
