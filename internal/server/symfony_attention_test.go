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

type timedSymfonyCollector struct {
	*collector.SymfonyCollector
	at time.Time
}

func (c *timedSymfonyCollector) Collect(ctx context.Context) (*collector.CollectionResult, error) {
	r, err := c.SymfonyCollector.Collect(ctx)
	c.at = c.at.Add(5 * time.Minute)
	r.PollStartedAt, r.PollFinishedAt = c.at, c.at
	return r, err
}

func TestSymfonyUnseen500Attention(t *testing.T) {
	ctx := t.Context()
	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "attention.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.RegisterTargets(ctx, []storage.TargetIdentity{{Name: "app", Type: config.TargetTypeSymfony}}); err != nil {
		t.Fatal(err)
	}
	type counts struct{ ok, unmatched, failed, observed int }
	payload := make(chan counts, 1)
	exporter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c := <-payload
		fmt.Fprintf(w, "app_request_durations_histogram_seconds_count{action=\"all\"} %d\n", c.observed)
		fmt.Fprintf(w, "app_http_requests_total{action=\"all\"} %d\n", c.ok+c.failed)
		for status, count := range map[int]int{2: c.ok, 4: c.unmatched, 5: c.failed} {
			if count > 0 {
				fmt.Fprintf(w, "app_http_%dxx_responses_total{action=\"all\"} %d\n", status, count)
			}
		}
	}))
	defer exporter.Close()
	client, err := prometheus.NewClient(time.Second, collector.DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &timedSymfonyCollector{
		SymfonyCollector: collector.NewSymfonyCollector("app", exporter.URL+"/metrics", "app", client),
		at:               time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
	mon, err := monitor.New("app", c, store, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := monitor.NewManager([]monitor.ManagedTarget{{
		Metadata: monitor.TargetMetadata{Name: "app", Type: config.TargetTypeSymfony}, Monitor: mon,
	}})
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithManagerRetentionCutoffAndFilesystem("127.0.0.1:0", manager, 0, nil, "", config.AttentionConfig{
		ErrorRatePercent: new(10.0), MinRequests: new(1), MinErrors: new(1),
	})
	poll := func(counters counts) attentionResponse {
		t.Helper()
		payload <- counters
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

	poll(counts{1, 1, 0, 2})
	partial := poll(counts{1, 1, 1, 2})
	if len(partial.Conditions) != 0 || len(partial.ClearedChecks) != 0 {
		t.Fatalf("partial scrape provided Attention evidence: %+v", partial)
	}
	first := poll(counts{1, 1, 1, 3})
	if len(first.Conditions) != 0 || len(first.ClearedChecks) != 0 {
		t.Fatalf("unseen 500 provided Attention evidence: %+v", first)
	}
	mixed := poll(counts{8, 2, 3, 13})
	if len(mixed.Conditions) != 1 || mixed.Conditions[0].Requests != 10 ||
		mixed.Conditions[0].Errors != 2 || mixed.Conditions[0].CoveredSeconds != 300 {
		t.Fatalf("mixed window did not raise an exact 2/10 warning: %+v", mixed)
	}
	poll(counts{18, 2, 3, 23})
	recovered := poll(counts{28, 2, 3, 33})
	if len(recovered.Conditions) != 0 || len(recovered.ClearedChecks) != 1 {
		t.Fatalf("healthy traffic did not clear Attention: %+v", recovered)
	}
}
