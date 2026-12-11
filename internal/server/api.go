package server

// This file serves JSON API and debug endpoints backed by monitor state.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/monitor"
	"github.com/pvrlabs/statlite/internal/storage"
)

const (
	restartStatusFound        = "found"
	restartStatusNone         = "none"
	restartStatusInvalidRange = "invalid_range"
	restartStatusUnavailable  = "unavailable"
)

type SummaryResponse struct {
	Targets        []monitor.TargetSummary `json:"targets"`
	SelectedTarget monitor.TargetMetadata  `json:"selected_target"`
	Monitor        monitor.Status          `json:"monitor"`
	Latest         interface{}             `json:"latest,omitempty"`
	// LatestRestart is the newest restart_detected timestamp in the selected
	// dashboard range (same range query params as series/events). Kept separate
	// from /api/events so the Recent events LIMIT does not hide restarts.
	LatestRestart        *time.Time               `json:"latest_restart,omitempty"`
	LatestRestartStatus  string                   `json:"latest_restart_status"`
	MetricsV1Integration string                   `json:"metrics_v1_integration,omitempty"`
	LatestPoint          *storage.SeriesPoint     `json:"latest_point,omitempty"`
	CurrentHostDisk      *storage.HostDiskCurrent `json:"current_host_disk,omitempty"`
	Now                  time.Time                `json:"now"`
}

func (s *Server) handleDebugPollNow(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}

	target := s.selectedTarget(r)
	snapshot, err := target.Monitor.PollNow(r.Context())
	if errors.Is(err, monitor.ErrPollingDisabled) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	status := http.StatusOK
	if err != nil {
		status = http.StatusBadGateway
	}
	writeJSON(w, status, snapshot)
}

func (s *Server) handleMonitorStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, s.selectedTarget(r).Monitor.Status())
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}
	target := s.selectedTarget(r)
	latest := target.Monitor.LatestSnapshot()
	resp := SummaryResponse{
		Targets:             s.manager.Summaries(),
		SelectedTarget:      target.Metadata,
		Monitor:             target.Monitor.Status(),
		Latest:              latest,
		LatestRestartStatus: restartStatusNone,
		Now:                 s.now(),
	}
	if target.Metadata.Type == config.TargetTypeStatliteMetrics && latest != nil {
		resp.MetricsV1Integration = latest.Result.MetricsV1Integration
	}
	// Restart history is optional enrichment. Preserve the core in-memory
	// summary when range parsing or its storage lookup fails, and report why the
	// timestamp is absent so callers can distinguish failures from no restart.
	if start, end, _, err := parseRangeAt(r, s.now()); err != nil {
		resp.LatestRestartStatus = restartStatusInvalidRange
	} else {
		start, cutoff, clamped := s.clampToRetention(start)
		if start.Before(end) {
			restart, err := target.Monitor.LatestEventByType(r.Context(), monitor.EventTypeRestartDetected, start, end)
			if err != nil {
				resp.LatestRestartStatus = restartStatusUnavailable
			} else if restart != nil {
				ts := restart.Timestamp.UTC()
				resp.LatestRestart = &ts
				resp.LatestRestartStatus = restartStatusFound
			}
			if r.URL.Query().Get("current") == "true" {
				if current, err := target.Monitor.DashboardCurrent(r.Context(), start, end); err == nil {
					storage.ConfigureDashboardCPU(current, dashboardCPUUnit(target.Metadata.Type))
					if clamped {
						clearCutoffCounterBaseline(current, cutoff)
					}
					resp.LatestPoint = current.LatestPoint
					resp.CurrentHostDisk = current.CurrentHostDisk
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleLatest(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}
	target := s.selectedTarget(r)
	latest := target.Monitor.LatestSnapshot()
	if latest == nil {
		http.Error(w, fmt.Sprintf("no poll has run yet for target %q", target.Metadata.Name), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, latest)
}

func (s *Server) handleSeries(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}

	start, end, dashRange, err := parseRangeAt(r, s.now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	start, cutoff, clamped := s.clampToRetention(start)
	if !start.Before(end) {
		writeJSON(w, http.StatusOK, &storage.Series{Start: start, End: end, Points: []storage.SeriesPoint{}})
		return
	}
	target := s.selectedTarget(r)
	bucket := dashboardBucketDuration(dashRange)
	var series *storage.Series
	if s.rawSeries {
		series, err = target.Monitor.Series(r.Context(), start, end)
	} else {
		series, err = target.Monitor.DashboardSeries(r.Context(), start, end, bucket)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("target %q: %v", target.Metadata.Name, err), http.StatusInternalServerError)
		return
	}
	storage.ConfigureDashboardCPU(series, dashboardCPUUnit(target.Metadata.Type))
	if clamped {
		clearCutoffCounterBaseline(series, cutoff)
	}
	// Aggregate after restart-aware deltas using the explicit dashboard scale.
	// Sparse series (at most one point per bucket) stay at native resolution.
	if !s.rawSeries {
		series = storage.AggregateSeries(series, bucket)
	}
	writeJSON(w, http.StatusOK, series)
}

func dashboardCPUUnit(targetType string) string {
	switch targetType {
	case config.TargetTypeStatliteMetrics, config.TargetTypeFastAPI, config.TargetTypeDjango,
		config.TargetTypeFlask, config.TargetTypeExpress, config.TargetTypeFastify,
		config.TargetTypeHono, config.TargetTypeAxum, config.TargetTypeActix:
		return "cores"
	default:
		return "ratio"
	}
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireGETWithManager(w, r) {
		return
	}

	start, end, _, err := parseRangeAt(r, s.now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	limit, err := parseOptionalLimit(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	start, _, _ = s.clampToRetention(start)
	if !start.Before(end) {
		writeJSON(w, http.StatusOK, []storage.Event{})
		return
	}
	target := s.selectedTarget(r)
	// The endpoint remains unlimited by default. Dashboard callers request their
	// own bounded Recent events result through the optional SQL-backed limit.
	events, err := target.Monitor.Events(r.Context(), start, end, limit)
	if err != nil {
		http.Error(w, fmt.Sprintf("target %q: %v", target.Metadata.Name, err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) requireGETWithManager(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	if s.manager == nil {
		http.Error(w, "monitor is not configured", http.StatusInternalServerError)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
