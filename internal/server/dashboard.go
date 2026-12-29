package server

// This file serves the dashboard HTML entry point.

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pvrlabs/statlite/internal/dashboard"
	"github.com/pvrlabs/statlite/internal/overview"
	"github.com/pvrlabs/statlite/internal/version"
)

// SetDashboardPollingInterval provides the configured interval for chart help.
// Call before serving.
func (s *Server) SetDashboardPollingInterval(interval time.Duration) {
	s.dashboardPollingInterval = interval
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	page := strings.ReplaceAll(dashboard.Page, "{{dashboard_script_url}}", dashboard.ScriptPath())
	page = strings.ReplaceAll(page, "{{dashboard_version}}", html.EscapeString(version.Version))
	pollingInterval := dashboardIntervalLabel(s.dashboardPollingInterval)
	page = strings.Replace(page, "{{dashboard_polling_interval}}", pollingInterval, 1)
	page = strings.Replace(page, "{{dashboard_raw_series}}", strconv.FormatBool(s.rawSeries), 1)
	attentionMarkup := ""
	if s.attention.IsEnabled() {
		attentionMarkup = dashboard.AttentionMarkup
	}
	page = strings.Replace(page, "{{dashboard_attention}}", attentionMarkup, 1)
	s.writePage(w, page)
}

func dashboardIntervalLabel(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	label := d.String()
	if d%time.Minute == 0 {
		label = strings.TrimSuffix(label, "0s")
	}
	if d%time.Hour == 0 {
		label = strings.TrimSuffix(label, "0m")
	}
	return label
}

func (s *Server) writePage(w http.ResponseWriter, page string) {
	var names []string
	if s.manager != nil {
		names = s.manager.Names()
	}
	data, _ := json.Marshal(names)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, strings.Replace(page, "{{targets}}", html.EscapeString(string(data)), 1))
}

func (s *Server) handleOverviewPage(w http.ResponseWriter, r *http.Request) {
	s.writePage(w, strings.Replace(dashboard.OverviewPage, "{{overview_script_url}}", dashboard.OverviewScriptPath, 1))
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}
	at := s.now()
	_, cutoff, _ := s.clampToRetention(at)
	snapshot, err := overview.Read(r.Context(), s.manager, s.manager.Names(), at, cutoff, s.manager.PollInterval())
	if err != nil {
		http.Error(w, "unable to read overview", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, snapshot)
}
