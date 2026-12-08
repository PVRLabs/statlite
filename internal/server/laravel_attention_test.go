package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/monitor"
	"github.com/pvrlabs/statlite/internal/prometheus"
	"github.com/pvrlabs/statlite/internal/storage"
)

type timedLaravelCollector struct {
	*collector.LaravelCollector
	at time.Time
}

func (c *timedLaravelCollector) Collect(ctx context.Context) (*collector.CollectionResult, error) {
	r, err := c.LaravelCollector.Collect(ctx)
	c.at = c.at.Add(5 * time.Minute)
	r.PollStartedAt, r.PollFinishedAt = c.at, c.at
	return r, err
}

func TestLaravelUnseen500Attention(t *testing.T) {
	ctx := t.Context()
	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "attention.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.RegisterTargets(ctx, []storage.TargetIdentity{{Name: "app", Type: config.TargetTypeLaravel}}); err != nil {
		t.Fatal(err)
	}
	payload := make(chan [2]int, 1)
	exporter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		counts := <-payload
		for idx, status := range []int{200, 500} {
			if counts[idx] > 0 {
				fmt.Fprintf(w, "app_http_requests_total{route=\"item/{id}\",method=\"GET\",status=\"%d\"} %d\n", status, counts[idx])
			}
		}
	}))
	defer exporter.Close()
	client, err := prometheus.NewClient(time.Second, collector.DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &timedLaravelCollector{
		LaravelCollector: collector.NewLaravelCollector("app", exporter.URL+"/metrics", "app", client),
		at:               time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
	mon, err := monitor.New("app", c, store, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := monitor.NewManager([]monitor.ManagedTarget{{
		Metadata: monitor.TargetMetadata{Name: "app", Type: config.TargetTypeLaravel}, Monitor: mon,
	}})
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithManagerRetentionCutoffAndFilesystem("127.0.0.1:0", manager, 0, nil, "", config.AttentionConfig{
		ErrorRatePercent: new(10.0), MinRequests: new(1), MinErrors: new(1),
	})
	poll := func(ok, failed int) attentionResponse {
		t.Helper()
		payload <- [2]int{ok, failed}
		if _, err := mon.PollNow(ctx); err != nil {
			t.Fatal(err)
		}
		s.FreezeDashboardTime(c.at)
		w := httptest.NewRecorder()
		s.httpServer.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/attention?target=app", nil))
		var response attentionResponse
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 200 {
			t.Fatalf("response %d: %s", w.Code, w.Body)
		}
		return response
	}

	poll(1, 0)
	first := poll(1, 1)
	if len(first.Conditions) != 0 || len(first.ClearedChecks) != 0 {
		t.Fatalf("unseen 500 provided Attention evidence: %+v", first)
	}
	mixed := poll(9, 3)
	if len(mixed.Conditions) != 1 || mixed.Conditions[0].Requests != 10 ||
		mixed.Conditions[0].Errors != 2 || mixed.Conditions[0].CoveredSeconds != 300 {
		t.Fatalf("mixed window did not raise an exact 2/10 warning: %+v", mixed)
	}
	poll(19, 3)
	recovered := poll(29, 3)
	if len(recovered.Conditions) != 0 || len(recovered.ClearedChecks) != 1 {
		t.Fatalf("healthy traffic did not clear Attention: %+v", recovered)
	}
}
