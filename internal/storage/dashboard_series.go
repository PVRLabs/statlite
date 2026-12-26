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

// DashboardQuery carries the settings applied before chart aggregation.
type DashboardQuery struct {
	Bucket       time.Duration
	PollInterval time.Duration
	CPUUnit      string
	Clamped      bool // Start is the retention cutoff.
}

// DashboardSeries returns chart points with native latest values. Long ranges
// normally sample endpoints. When endpoint selection exceeds its cap, aggregate
// the raw points while reading them. Callers can aggregate either result.
func (s *Store) DashboardSeries(ctx context.Context, targetName string, start, end time.Time, query DashboardQuery) (*Series, error) {
	switch query.Bucket {
	case 30 * time.Minute, 2 * time.Hour, 6 * time.Hour:
		return s.readDashboardSeries(ctx, targetName, start, end, query, false)
	default:
		series, err := s.Series(ctx, targetName, start, end)
		if err == nil {
			query.prepare(series)
		}
		return series, err
	}
}

func (q DashboardQuery) prepare(series *Series) {
	for i := range series.Points {
		series.Points[i].markExtended(q.PollInterval)
	}
	if q.CPUUnit != "" {
		ConfigureDashboardCPU(series, q.CPUUnit)
	}
	if q.Clamped {
		ClearCutoffCounterBaseline(series, series.Start)
	}
}

// DashboardCurrent reads only the native latest point and its counter baselines.
func (s *Store) DashboardCurrent(ctx context.Context, targetName string, start, end time.Time) (*Series, error) {
	return s.readDashboardSeries(ctx, targetName, start, end, DashboardQuery{}, true)
}

func (s *Store) readDashboardSeries(ctx context.Context, targetName string, start, end time.Time, query DashboardQuery, currentOnly bool) (*Series, error) {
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
	series, err := s.dashboardSeries(ctx, tx, targetName, start, end, query, currentOnly)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit dashboard series read: %w", err)
	}
	return series, nil
}

func (s *Store) dashboardSeries(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, query DashboardQuery, currentOnly bool) (*Series, error) {
	var selected []pollSamples
	if !currentOnly {
		ids, err := dashboardPollIDs(ctx, db, targetName, start, end, query.Bucket)
		if err != nil {
			return nil, err
		}
		if ids == nil {
			return streamDashboardBuckets(ctx, db, targetName, start, end, query)
		}
		if len(ids) == 0 {
			series := &Series{Start: start.UTC(), End: end.UTC(), Points: []SeriesPoint{}}
			query.prepare(series)
			return series, nil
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
		return &Series{Start: start.UTC(), End: end.UTC(), CPUUnit: query.CPUUnit}, nil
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
		withinWindow, err = previousCounterValuesFrom(ctx, db, targetName, latestStart, nativeKeys, start)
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
	previous, err := previousCounterValuesFrom(ctx, db, targetName, start, keys, time.Time{})
	if err != nil {
		return nil, err
	}
	series := &Series{Start: start.UTC(), End: end.UTC()}
	if !currentOnly {
		series = dashboardSeriesFromPolls(selected, start, end, maps.Clone(previous))
	}
	maps.Copy(previous, withinWindow)
	native := dashboardSeriesFromPolls(nativePolls, latestStart, end, previous)
	native.finishPoints()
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
	query.prepare(series)
	return series, nil
}

// streamDashboardBuckets keeps at most one point per bucket plus the native
// latest point. Preserve individual timestamps until a bucket has two points,
// matching AggregateSeries for sparse windows.
func streamDashboardBuckets(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, query DashboardQuery) (*Series, error) {
	series := &Series{Start: start.UTC(), End: end.UTC(), CPUUnit: query.CPUUnit}
	var latest SeriesPoint
	var scratch bucketAccumulator
	var acc *bucketAccumulator
	add := func(point SeriesPoint) {
		bucket := clockBucketStart(point.Timestamp, query.Bucket)
		if bucket.Before(start) {
			bucket = series.Start
		}
		if acc == nil || !acc.start.Equal(bucket) {
			if acc != nil {
				series.Points = append(series.Points, acc.point())
			}
			scratch = bucketAccumulator{start: bucket}
			acc = &scratch
		}
		acc.add(point)
	}
	err := readSeriesPoints(ctx, db, targetName, start, end, nil, time.Time{}, func(point SeriesPoint) {
		if query.CPUUnit != "" {
			series.filterDashboardCPU(&point)
		}
		if series.LatestPoint == nil {
			series.FirstPollID = point.PollID
			if query.Clamped {
				clearSeriesCounterFields(&point)
			}
			series.LatestPoint = &latest
		}
		point.markExtended(query.PollInterval)
		latest = point
		if acc == nil {
			n := len(series.Points)
			bucket := clockBucketStart(point.Timestamp, query.Bucket)
			if n == 0 || !clockBucketStart(series.Points[n-1].Timestamp, query.Bucket).Equal(bucket) {
				series.Points = append(series.Points, point)
				return
			}
			sparse := series.Points
			series.Points = nil
			for _, prior := range sparse {
				add(prior)
			}
		}
		add(point)
	})
	if err != nil {
		return nil, err
	}
	if acc != nil {
		series.BucketMS = query.Bucket.Milliseconds()
		series.Points = append(series.Points, acc.point())
	}
	clearPointIntervalMetadata(&latest)
	series.CurrentHostDisk = currentHostDisk(latest)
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

// dashboardSeriesFromPolls builds only the window and points. Call finishPoints
// or supply first poll, latest point and disk metadata from native reads.
func dashboardSeriesFromPolls(polls []pollSamples, start, end time.Time, previous map[string]counterValue) *Series {
	series := &Series{Start: start.UTC(), End: end.UTC()}
	// Legacy timestamp text can sort inside the window but parse before start.
	if len(polls) > 0 && !slices.ContainsFunc(polls, func(p pollSamples) bool {
		return p.timestamp.Before(start)
	}) {
		series.Points = make([]SeriesPoint, 0, len(polls))
	}
	for _, poll := range polls {
		series.appendPoll(poll, previous)
	}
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
	for i := range series.Points {
		series.filterDashboardCPU(&series.Points[i])
	}
	series.filterDashboardCPU(series.LatestPoint)
}

func (series *Series) filterDashboardCPU(point *SeriesPoint) {
	if point == nil || point.ProcessCPUUsage == nil {
		return
	}
	if point.cpuUnit == "" {
		series.CPUUnitAssumed = true
	} else if point.cpuUnit != series.CPUUnit {
		point.ProcessCPUUsage = nil
		series.CPUUnitConflict = true
	}
}

// ClearCutoffCounterBaseline removes deltas across the retention boundary.
func ClearCutoffCounterBaseline(series *Series, cutoff time.Time) {
	if series == nil {
		return
	}
	if series.FirstPollID != 0 && series.LatestPoint != nil &&
		series.LatestPoint.PollID == series.FirstPollID && !series.LatestPoint.Timestamp.Before(cutoff) {
		clearSeriesCounterFields(series.LatestPoint)
	}
	// The first point at or after the retained cutoff is the new counter baseline.
	// Search by timestamp rather than assuming storage order.
	cutoffIndex := -1
	for i, point := range series.Points {
		if point.Timestamp.Before(cutoff) {
			continue
		}
		if cutoffIndex == -1 || point.Timestamp.Before(series.Points[cutoffIndex].Timestamp) {
			cutoffIndex = i
		}
	}
	if cutoffIndex == -1 {
		return
	}
	cutoffPoint := &series.Points[cutoffIndex]
	clearSeriesCounterFields(cutoffPoint)
}

func clearSeriesCounterFields(point *SeriesPoint) {
	point.Requests = nil
	point.HTTP404 = nil
	point.HTTP4xx = nil
	point.HTTP5xx = nil
	point.AverageLatencySeconds = nil
	clearPointIntervalMetadata(point)
}
