package server

// This file serves the dashboard HTML entry point.

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pvrlabs/statlite/internal/dashboard"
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

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
	fmt.Fprint(w, page)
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
