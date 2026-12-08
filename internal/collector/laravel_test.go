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

func laravelTuple(route, status string, requests, duration int, sum float64) string {
	return fmt.Sprintf(`app_http_requests_total{route=%q,method="GET",status=%q} %d
app_http_request_duration_seconds_count{status=%q,route=%q,method="GET"} %d
app_http_request_duration_seconds_sum{method="GET",status=%q,route=%q} %g
`, route, status, requests, status, route, duration, status, route, sum)
}

func TestLaravelContinuityAndIndependentDuration(t *testing.T) {
	polls := []struct {
		body              string
		status            int
		breaks            bool
		requests, latency float64 // Negative values require omission.
	}{
		{laravelTuple("ok", "200", 2, 2, 1) + laravelTuple("unnamed", "404", 5, 5, 1), 200, true, 7, 2},
		{laravelTuple("ok", "200", 6, 5, 2) + laravelTuple("unnamed", "404", 5, 5, 1), 200, false, 11, -1},
		{laravelTuple("ok", "200", 6, 6, 3) + laravelTuple("unnamed", "404", 5, 5, 1), 200, false, 11, 4},
		{laravelTuple("ok", "200", 20, 20, 6) + laravelTuple("unnamed", "404", 1, 1, 0.1), 200, true, 21, 6.1},
		{"", 503, true, -1, -1},
		{laravelTuple("ok", "200", 22, 22, 7), 200, true, 22, 7},
		{"\n", 200, true, -1, -1},
		{laravelTuple("ok", "200", 23, 23, 8), 200, true, 23, 8},
	}
	body := make(chan int, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		p := polls[<-body]
		w.WriteHeader(p.status)
		fmt.Fprint(w, p.body)
	}))
	defer server.Close()
	client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := NewLaravelCollector("app", server.URL+"/metrics", "app", client)
	for i, step := range polls {
		body <- i
		result, err := c.Collect(t.Context())
		if (err != nil) != (step.status != 200) || result.CounterContinuityBreak != step.breaks {
			t.Fatalf("poll %d = %+v, error = %v", i, result, err)
		}
		for key, want := range map[string]float64{"http_requests_total": step.requests, "http_request_time_total_seconds": step.latency} {
			got := -1.0
			for _, sample := range result.Samples {
				if sample.Key == key {
					got = sample.Value
				}
			}
			if got != want {
				t.Errorf("poll %d %s = %g, want %g", i, key, got, want)
			}
		}
	}
}

func TestLaravelSelectionValidationAndLimits(t *testing.T) {
	selected := laravelTuple("missing", "404", 2, 2, 1) + laravelTuple("bad", "400", 3, 3, 1) + laravelTuple("err", "500", 1, 1, 1)
	request := strings.SplitN(selected, "\n", 2)[0] + "\n"
	var excess strings.Builder
	for i := range maxPrometheusHTTPTuples + 1 {
		excess.WriteString(laravelTuple(fmt.Sprint(i), "200", 1, 1, 0.1))
	}
	for _, tc := range []struct {
		name, body string
		requests   int
		latency    bool
	}{
		{"isolation", selected + laravelTuple("metrics", "200", 20, 20, 0) + strings.ReplaceAll(selected, "app_", "app_extra_"), 6, true},
		{"grouped status", laravelTuple("bad", "4xx", 1, 1, 1), -1, false},
		{"malformed status", laravelTuple("bad", "+40", 1, 1, 1), -1, false},
		{"extra label", strings.ReplaceAll(request, "method=", `extra="x",method=`), -1, false},
		{"duplicate count", selected + request, -1, false},
		{"partial histogram", request, 2, false},
		{"duplicate histogram", selected + strings.Split(selected, "\n")[1] + "\n", 6, false},
		{"selected limit", excess.String(), -1, false},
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
			s, err := scrapeNativeHTTP(t.Context(), server.URL+"/metrics", client, laravelProfile("app"))
			if tc.requests < 0 {
				if err == nil {
					t.Fatal("invalid scrape succeeded")
				}
				return
			}
			if err != nil || s.totals.requests != float64(tc.requests) {
				t.Fatalf("scrape=%+v err=%v", s, err)
			}
			if tc.name == "isolation" && (s.totals.notFound != 2 || s.totals.clientErrors != 5 || s.totals.serverErrors != 1) {
				t.Fatalf("incorrect status totals: %+v", s.totals)
			}
			if _, _, valid := s.durationTotal(); valid != tc.latency {
				t.Fatalf("latency available = %v", valid)
			}
		})
	}
}
