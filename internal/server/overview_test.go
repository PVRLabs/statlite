package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/dashboard"
	"github.com/pvrlabs/statlite/internal/overview"
	"github.com/pvrlabs/statlite/internal/storage"
)

func TestOverview(t *testing.T) {
	store, err := storage.Open(t.Context(), t.TempDir()+"/overview.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	registerServerTestTargets(t, store)
	alpha := newServerTestMonitor(t, "alpha", store, &sequenceCollector{})
	beta := newServerTestMonitor(t, "beta", store, &sequenceCollector{})
	server := NewWithManager("", newServerTestManager(t, alpha, beta))
	at := time.Date(2026, 12, 28, 14, 30, 0, 0, time.UTC)
	server.now = func() time.Time { return at }
	request := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.httpServer.Handler.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	page := request("GET", "/overview").Body.String()
	for _, fragment := range []string{dashboard.OverviewScriptPath, `id="message"></div>`, "alpha", "beta"} {
		if !strings.Contains(page, fragment) {
			t.Errorf("missing %q", fragment)
		}
	}
	for _, fragment := range []string{dashboard.ChartJSPath, dashboard.ScriptPath(), "/api/summary", "{{"} {
		if strings.Contains(page, fragment) {
			t.Errorf("unexpected %q", fragment)
		}
	}
	if w := request("GET", dashboard.OverviewScriptPath); w.Code != 200 || w.Body.String() != dashboard.OverviewScript {
		t.Fatal("overview script missing")
	}
	if w := request("POST", "/api/overview"); w.Code != 405 {
		t.Fatalf("POST status %d", w.Code)
	}
	w := request("GET", "/api/overview")
	var snapshot overview.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || !snapshot.At.Equal(at) || len(snapshot.Rows) != 2 {
		t.Fatalf("unexpected snapshot status %d at %v with %d rows", w.Code, snapshot.At, len(snapshot.Rows))
	}
	for i, name := range []string{"alpha", "beta"} {
		row := snapshot.Rows[i]
		if row.Target != name || row.LastHour.Errors.Requests != 0 {
			t.Fatalf("invalid empty row for %s", name)
		}
		for j, h := range row.Hours {
			if h.Status != "gray" || !h.Reasons.Missing || h.InProgress != (j == 23) || !h.Start.Equal(at.Truncate(time.Hour).Add(time.Duration(j-23)*time.Hour)) {
				t.Fatalf("hour %d: %+v", j, h)
			}
		}
	}
	store.Close()
	if w := request("GET", "/api/overview"); w.Code != 500 {
		t.Fatalf("query failure status %d", w.Code)
	}
}
