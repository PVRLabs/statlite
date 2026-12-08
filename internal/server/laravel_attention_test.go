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

type timedNativeHTTPCollector struct {
	monitor.Collector
	at time.Time
}

func (c *timedNativeHTTPCollector) Collect(ctx context.Context) (*collector.CollectionResult, error) {
	r, err := c.Collector.Collect(ctx)
	c.at = c.at.Add(5 * time.Minute)
	r.PollStartedAt, r.PollFinishedAt = c.at, c.at
	return r, err
}

func TestNativeHTTPUnseen500Attention(t *testing.T) {
	for _, target := range []struct {
		kind, family, routeLabel string
		newCollector             func(string, *prometheus.Client) monitor.Collector
	}{
		{config.TargetTypeLaravel, "app_http_requests_total", "route", func(url string, client *prometheus.Client) monitor.Collector {
			return collector.NewLaravelCollector("app", url, "app", client)
		}},
		{config.TargetTypeAxum, "axum_http_requests_total", "endpoint", func(url string, client *prometheus.Client) monitor.Collector {
			return collector.NewAxumCollector("app", url, client)
		}},
		{config.TargetTypeActix, "actix_http_requests_total", "endpoint", func(url string, client *prometheus.Client) monitor.Collector {
			return collector.NewActixCollector("app", url, client)
		}},
	} {
		t.Run(target.kind+"/http-only", func(t *testing.T) {
			checkNativeHTTPAttention(t, target.kind, target.family, target.routeLabel, target.newCollector, false)
		})
		if target.kind != config.TargetTypeLaravel {
			t.Run(target.kind+"/process", func(t *testing.T) {
				checkNativeHTTPAttention(t, target.kind, target.family, target.routeLabel, target.newCollector, true)
			})
		}
	}
}

func checkNativeHTTPAttention(t *testing.T, kind, family, routeLabel string, newCollector func(string, *prometheus.Client) monitor.Collector, process bool) {
	ctx := t.Context()
	store, err := storage.Open(ctx, filepath.Join(t.TempDir(), "attention.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.RegisterTargets(ctx, []storage.TargetIdentity{{Name: "app", Type: kind}}); err != nil {
		t.Fatal(err)
	}
	payload := make(chan [2]int, 1)
	exporter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		counts := <-payload
		if process {
			fmt.Fprintln(w, "process_start_time_seconds 1700000000")
		}
		for idx, status := range []int{200, 500} {
			if counts[idx] > 0 {
				fmt.Fprintf(w, "%s{%s=\"/item/{id}\",method=\"GET\",status=\"%d\"} %d\n", family, routeLabel, status, counts[idx])
			}
		}
	}))
	defer exporter.Close()
	client, err := prometheus.NewClient(time.Second, collector.DirectRoutePrometheusLimits(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &timedNativeHTTPCollector{
		Collector: newCollector(exporter.URL+"/metrics", client),
		at:        time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
	}
	mon, err := monitor.New("app", c, store, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := monitor.NewManager([]monitor.ManagedTarget{{
		Metadata: monitor.TargetMetadata{Name: "app", Type: kind}, Monitor: mon,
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
	coveredSeconds := 300.0
	if process {
		if len(first.Conditions) != 1 || first.Conditions[0].Requests != 1 || first.Conditions[0].Errors != 1 {
			t.Fatalf("first same-process error did not count: %+v", first)
		}
		poll(1, 1)
		coveredSeconds = 600
	} else if len(first.Conditions) != 0 || len(first.ClearedChecks) != 0 {
		t.Fatalf("unseen 500 provided Attention evidence: %+v", first)
	}
	mixed := poll(9, 3)
	if len(mixed.Conditions) != 1 || mixed.Conditions[0].Requests != 10 ||
		mixed.Conditions[0].Errors != 2 || mixed.Conditions[0].CoveredSeconds != coveredSeconds {
		t.Fatalf("mixed window did not raise an exact 2/10 warning: %+v", mixed)
	}
	poll(19, 3)
	recovered := poll(29, 3)
	if len(recovered.Conditions) != 0 || len(recovered.ClearedChecks) != 1 {
		t.Fatalf("healthy traffic did not clear Attention: %+v", recovered)
	}
}
