package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/storage"
)

func TestLaravelUnseenErrorContinuity(t *testing.T) {
	type counts struct{ ok, errors int }
	payload := make(chan counts, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		step := <-payload
		for _, tuple := range []struct{ status, count int }{{200, step.ok}, {500, step.errors}} {
			if tuple.count == 0 {
				continue
			}
			labels := fmt.Sprintf(`{route="item/{id}",method="GET",status="%d"}`, tuple.status)
			fmt.Fprintf(w, "app_http_requests_total%s %d\napp_http_request_duration_seconds_count%s %d\napp_http_request_duration_seconds_sum%s %d\n",
				labels, tuple.count, labels, tuple.count, labels, tuple.count)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "statlite.yaml")
	yaml := fmt.Sprintf(`server:
  listen: 127.0.0.1:9090
storage:
  sqlite_path: ./statlite.sqlite
polling:
  interval: 1m
targets:
  - name: app
    type: laravel
    url: %q
    prometheus_namespace: app
`, server.URL+"/metrics")
	if err := os.WriteFile(path, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	store, err := storage.Open(ctx, filepath.Join(dir, "statlite.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.RegisterTargets(ctx, []storage.TargetIdentity{{Name: "app", Type: config.TargetTypeLaravel}}); err != nil {
		t.Fatal(err)
	}
	manager, err := NewMonitorManager(cfg.Targets, store, time.Second, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	target, ok := manager.ExactTarget("app")
	if !ok || target.Monitor.IntegrationType() != config.TargetTypeLaravel {
		t.Fatalf("target = %+v", target)
	}
	start := time.Now().Add(-time.Millisecond)
	for i, step := range []counts{{1, 0}, {1, 1}, {9, 3}} {
		payload <- step
		poll, err := target.Monitor.PollNow(ctx)
		if err != nil || poll.Result.MetricsSource != collector.LaravelMetricsSource {
			t.Fatalf("poll = %+v, error = %v", poll, err)
		}
		if i == 1 {
			// No contribution from the unseeded 500, including no denominator.
			window, err := store.AttentionHTTP5xx(ctx, "app", start, start.Add(2*time.Minute), time.Minute)
			if err != nil || window.Errors != 0 || window.Requests != 0 || window.Covered != 0 || window.Adequate {
				t.Fatalf("unseeded attention window = %+v, error = %v", window, err)
			}
		}
	}
	window, err := store.AttentionHTTP5xx(ctx, "app", start, start.Add(2*time.Minute), time.Minute)
	if err != nil || window.Errors != 2 || window.Requests != 10 || window.Covered <= 0 {
		t.Fatalf("recovered attention input = %+v, error = %v", window, err)
	}
	series, err := target.Monitor.Series(ctx, start, time.Now().Add(time.Second))
	if err != nil || len(series.Points) != 3 {
		t.Fatalf("series = %+v, error = %v", series, err)
	}
	firstError, recovered := series.Points[1], series.Points[2]
	if firstError.Requests != nil || firstError.HTTP5xx != nil || firstError.AverageLatencySeconds != nil ||
		recovered.Requests == nil || *recovered.Requests != 10 || recovered.HTTP5xx == nil || *recovered.HTTP5xx != 2 ||
		recovered.AverageLatencySeconds == nil || *recovered.AverageLatencySeconds != 1 {
		t.Fatalf("unexpected stored points: first error=%+v recovered=%+v", firstError, recovered)
	}
}
