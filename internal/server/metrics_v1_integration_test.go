package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/monitor"
)

func TestDashboardSummaryUsesSelectedLatestMetricsV1Integration(t *testing.T) {
	var fields atomic.Value
	fields.Store(`,"integration":"axum"`)
	producer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"schema":"statlite-metrics/v1","status":"UP"`+fields.Load().(string)+`}`)
	}))
	defer producer.Close()
	client, err := collector.NewStatliteMetricsClient(producer.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	store := newPublicTestStore(t)
	app := newServerTestMonitor(t, "app", store, collector.NewStatliteMetricsCollector("app", client))
	other := newServerTestMonitor(t, "other", store, &countingCollector{})
	manager, err := monitor.NewManager([]monitor.ManagedTarget{
		{Metadata: monitor.TargetMetadata{Name: "app", Type: config.TargetTypeStatliteMetrics}, Monitor: app},
		{Metadata: monitor.TargetMetadata{Name: "other", Type: config.TargetTypeStatliteMetrics}, Monitor: other},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := NewWithManager("", manager)
	assertSummary := func(target, want string) {
		t.Helper()
		response := httptest.NewRecorder()
		server.httpServer.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/summary?target="+target, nil))
		var summary SummaryResponse
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &summary) != nil {
			t.Fatalf("summary: %d %s", response.Code, response.Body.String())
		}
		if summary.SelectedTarget.Name != target || summary.SelectedTarget.Type != config.TargetTypeStatliteMetrics || summary.MetricsV1Integration != want {
			t.Fatalf("summary for %s: got metadata %+v and integration %q, want integration %q", target, summary.SelectedTarget, summary.MetricsV1Integration, want)
		}
		if want == "" && strings.Contains(response.Body.String(), "metrics_v1_integration") {
			t.Fatal("summary serialized empty integration metadata")
		}
	}

	assertSummary("app", "")
	for _, poll := range []struct{ field, want string }{
		{`,"integration":"axum"`, "axum"},
		{`,"integration":"nextjs"`, "nextjs"},
		{`,"integration":"my Framework-v1.2_custom"`, "my Framework-v1.2_custom"},
		{`,"integration":"<app>"`, ""},
		{"", ""},
	} {
		fields.Store(poll.field)
		if _, err := app.PollNow(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertSummary("app", poll.want)
		assertSummary("other", "")
	}
}
