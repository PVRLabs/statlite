package storage

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
)

// Match the size of the public metrics bound, comfortably within the supported
// SQLite build's parameter limit. Allow ordinary failed-poll groups as well as
// successful endpoints while keeping selection state and query size bounded.
const dashboardPollLimit = PublicMetricsPollLimit

// DashboardSeries returns endpoint-sampled chart points for the 7d/30d/90d bucket
// scales, with independently derived native latest values. Other scales keep
// the ordinary series path. Callers aggregate the returned chart points.
//
// Long-range gauges and counters are approximate: skipped missing samples or
// same-run resets can change counter totals, bucket attribution, and latency.
// Raw samples remain authoritative; no stored data is changed.
func (s *Store) DashboardSeries(ctx context.Context, targetName string, start, end time.Time, bucket time.Duration) (*Series, error) {
	if bucket != 30*time.Minute && bucket != 2*time.Hour && bucket != 6*time.Hour {
		return s.Series(ctx, targetName, start, end)
	}
	return s.readDashboardSeries(ctx, targetName, start, end, bucket, false)
}

// DashboardCurrent reads only the native latest point and its counter baselines.
func (s *Store) DashboardCurrent(ctx context.Context, targetName string, start, end time.Time) (*Series, error) {
	return s.readDashboardSeries(ctx, targetName, start, end, 0, true)
}

func (s *Store) readDashboardSeries(ctx context.Context, targetName string, start, end time.Time, bucket time.Duration, currentOnly bool) (*Series, error) {
	if strings.TrimSpace(targetName) == "" {
		return nil, fmt.Errorf("target name is required")
	}
	if !start.Before(end) {
		return nil, fmt.Errorf("series start must be before end")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin dashboard series read: %w", err)
	}
	defer tx.Rollback()
	series, err := s.dashboardSeries(ctx, tx, targetName, start, end, bucket, currentOnly)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit dashboard series read: %w", err)
	}
	return series, nil
}

func (s *Store) dashboardSeries(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, bucket time.Duration, currentOnly bool) (*Series, error) {
	var selected []pollSamples
	if !currentOnly {
		ids, err := dashboardPollIDs(ctx, db, targetName, start, end, bucket)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			// Nil means selection exceeded the cap; empty means no polls. The
			// ordinary path handles both, including native latest on fallback.
			return s.seriesForPolls(ctx, db, targetName, start, end, ids, time.Time{})
		}
		selected, err = loadDashboardPolls(ctx, db, targetName, start, end, ids)
		if err != nil {
			return nil, err
		}
	}

	// Find the last poll timestamp with a relevant sample, not just the last
	// attempted poll or the last selected endpoint. Reading every poll tied at
	// this timestamp preserves (started_at, id) counter ordering, including
	// per-counter baselines across missing samples and observed restarts.
	args := []any{targetName, formatSortableTime(start), formatSortableTime(end)}
	for _, key := range seriesMetricKeys {
		args = append(args, key)
	}
	var stamp string
	err := db.QueryRowContext(ctx, `
SELECT p.started_at FROM polls p JOIN targets t ON t.id = p.target_id
WHERE t.name = ? AND p.started_at >= ? AND p.started_at <= ?
  AND EXISTS (SELECT 1 FROM metric_samples ms WHERE ms.poll_id = p.id
    AND ms.metric_key IN (`+sqlPlaceholders(len(seriesMetricKeys))+`))
ORDER BY p.started_at DESC, p.id DESC LIMIT 1
`, args...).Scan(&stamp)
	if err == sql.ErrNoRows {
		return &Series{Start: start.UTC(), End: end.UTC()}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query native latest series timestamp: %w", err)
	}
	latestStart, err := parseStoredTime(stamp)
	if err != nil {
		return nil, fmt.Errorf("parse native latest series timestamp: %w", err)
	}
	nativePolls, err := loadDashboardPolls(ctx, db, targetName, latestStart, end, nil)
	if err != nil {
		return nil, err
	}

	// Native latest uses actual previous readings, including polls that
	// endpoint selection skipped. Reuse pre-window values only for native
	// keys that have no closer reading.
	nativeKeys := dashboardCounterKeys(nativePolls)
	var withinWindow map[string]counterValue
	if latestStart.After(start) {
		withinWindow, err = s.previousCounterValuesFrom(ctx, db, targetName, latestStart, nativeKeys, start)
		if err != nil {
			return nil, err
		}
	}
	keys := dashboardCounterKeys(selected)
	for _, key := range nativeKeys {
		if _, found := withinWindow[key]; !found && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	previous, err := s.previousCounterValuesFrom(ctx, db, targetName, start, keys, time.Time{})
	if err != nil {
		return nil, err
	}
	series := &Series{Start: start.UTC(), End: end.UTC()}
	if !currentOnly {
		series = dashboardSeriesFromPolls(selected, start, end, maps.Clone(previous))
	}
	maps.Copy(previous, withinWindow)
	native := dashboardSeriesFromPolls(nativePolls, latestStart, end, previous)
	series.LatestPoint = native.LatestPoint
	series.CurrentHostDisk = native.CurrentHostDisk
	// Retention clears the first native point's baseline. That point may be
	// absent from the selected endpoints, so preserve its identity separately.
	err = db.QueryRowContext(ctx, `
SELECT p.id FROM polls p JOIN targets t ON t.id = p.target_id
WHERE t.name = ? AND p.started_at >= ? AND p.started_at <= ?
  AND EXISTS (SELECT 1 FROM metric_samples ms WHERE ms.poll_id = p.id
    AND ms.metric_key IN (`+sqlPlaceholders(len(seriesMetricKeys))+`))
ORDER BY p.started_at ASC, p.id ASC LIMIT 1
`, args...).Scan(&series.FirstPollID)
	if err != nil {
		return nil, fmt.Errorf("query first native series poll: %w", err)
	}
	return series, nil
}

// Only buffer the bounded selection and the polls at the latest usable
// timestamp. The raw and public paths continue to stream their samples.
func loadDashboardPolls(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, ids []int64) ([]pollSamples, error) {
	polls := make([]pollSamples, 0, len(ids))
	err := readSeriesPolls(ctx, db, targetName, start, end, ids, ids != nil, func(poll pollSamples) error {
		polls = append(polls, poll)
		return nil
	})
	if err == nil && ids != nil {
		// Match SQLite's timestamp text ordering, including legacy values.
		slices.SortFunc(polls, func(a, b pollSamples) int {
			if order := strings.Compare(a.storedTimestamp, b.storedTimestamp); order != 0 {
				return order
			}
			return cmp.Compare(a.pollID, b.pollID)
		})
	}
	return polls, err
}

func dashboardCounterKeys(polls []pollSamples) []string {
	var keys []string
	for _, key := range seriesCounterKeys {
		for _, poll := range polls {
			if sample, ok := poll.samples[key]; ok && sample.kind == collector.MetricKindCounter {
				keys = append(keys, key)
				break
			}
		}
	}
	return keys
}

func dashboardSeriesFromPolls(polls []pollSamples, start, end time.Time, previous map[string]counterValue) *Series {
	series := &Series{Start: start.UTC(), End: end.UTC()}
	for _, poll := range polls {
		series.appendPoll(poll, previous)
	}
	series.finishPoints()
	return series
}

// scanDashboardPollIDs retains first/last polls per stable UTC bucket and app run.
// A nil result requests a raw fallback; an empty non-nil result is an empty
// window. Stop before either the endpoint list or selection state exceeds the
// cap, rather than constructing an unbounded IN query during restart churn.
func scanDashboardPollIDs(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, bucket time.Duration) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `
SELECT p.id, p.started_at, p.app_run_id
FROM polls p JOIN targets t ON t.id = p.target_id
WHERE t.name = ? AND p.started_at >= ? AND p.started_at <= ?
ORDER BY p.started_at ASC, p.id ASC
`, targetName, formatSortableTime(start), formatSortableTime(end))
	if err != nil {
		return nil, fmt.Errorf("query dashboard polls: %w", err)
	}
	defer rows.Close()
	type group struct {
		bucket time.Time
		run    sql.NullInt64
	}
	type endpoints struct{ first, last int64 }
	groups := make(map[group]endpoints)
	count := 0
	for rows.Next() {
		var id int64
		var stamp string
		var run sql.NullInt64
		if err := rows.Scan(&id, &stamp, &run); err != nil {
			return nil, fmt.Errorf("scan dashboard poll: %w", err)
		}
		ts, err := parseStoredTime(stamp)
		if err != nil {
			return nil, fmt.Errorf("parse dashboard poll timestamp: %w", err)
		}
		key := group{clockBucketStart(ts, bucket), run}
		pair, exists := groups[key]
		if !exists || pair.first == pair.last {
			if count == dashboardPollLimit {
				return nil, nil
			}
			count++
		}
		if !exists {
			pair.first = id
		}
		pair.last = id
		groups[key] = pair
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dashboard polls: %w", err)
	}
	ids := make([]int64, 0, count)
	for _, pair := range groups {
		ids = append(ids, pair.first)
		if pair.last != pair.first {
			ids = append(ids, pair.last)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// ConfigureDashboardCPU selects one unit for a chart before aggregation.
// Only dashboard callers use it: raw samples and public API values stay intact.
// Missing historical units use the configured integration's unit with a notice.
func ConfigureDashboardCPU(series *Series, unit string) {
	if series == nil {
		return
	}
	series.CPUUnit = unit
	filter := func(point *SeriesPoint) {
		if point == nil || point.ProcessCPUUsage == nil {
			return
		}
		if point.cpuUnit == "" {
			series.CPUUnitAssumed = true
		} else if point.cpuUnit != unit {
			point.ProcessCPUUsage = nil
			series.CPUUnitConflict = true
		}
	}
	for i := range series.Points {
		filter(&series.Points[i])
	}
	filter(series.LatestPoint)
}
