package storage

// This file builds dashboard time series and computes counter deltas at query time.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
)

func (s *Store) Series(ctx context.Context, targetName string, start, end time.Time) (*Series, error) {
	return s.series(ctx, targetName, start, end, false, time.Time{})
}

type seriesQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const PublicMetricsPollLimit = 4096

// BoundedSeries reads at most PublicMetricsPollLimit polls before loading samples.
// Counter baselines before retentionCutoff are ineligible. A read transaction
// keeps the poll selection and counter baselines consistent.
func (s *Store) BoundedSeries(ctx context.Context, targetName string, start, end, retentionCutoff time.Time) (*Series, error) {
	return s.series(ctx, targetName, start, end, true, retentionCutoff)
}

func publicPollIDs(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `
SELECT p.id FROM targets t JOIN polls p ON p.target_id = t.id
WHERE t.name = ? AND p.started_at >= ? AND p.started_at <= ?
ORDER BY p.started_at ASC, p.id ASC LIMIT ?
`, targetName, formatSortableTime(start), formatSortableTime(end), PublicMetricsPollLimit+1)
	if err != nil {
		return nil, fmt.Errorf("query public metric polls: %w", err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan public metric poll: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate public metric polls: %w", err)
	}
	if len(ids) > PublicMetricsPollLimit {
		return nil, fmt.Errorf("public metrics poll limit exceeded: more than %d polls in window", PublicMetricsPollLimit)
	}
	return ids, nil
}

func (s *Store) series(ctx context.Context, targetName string, start, end time.Time, bounded bool, retentionCutoff time.Time) (*Series, error) {
	if strings.TrimSpace(targetName) == "" {
		return nil, fmt.Errorf("target name is required")
	}
	if !start.Before(end) {
		return nil, fmt.Errorf("series start must be before end")
	}

	// Baselines are read while the sample cursor is open. Use the same
	// connection and snapshot for both queries.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin series read: %w", err)
	}
	defer tx.Rollback()
	var ids []int64
	if bounded {
		ids, err = publicPollIDs(ctx, tx, targetName, start, end)
		if err != nil {
			return nil, err
		}
	}
	series, err := seriesForPolls(ctx, tx, targetName, start, end, ids, retentionCutoff)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit series read: %w", err)
	}
	return series, nil
}

var seriesCounterKeys = []string{
	"http_requests_total",
	"http_404_total",
	"http_4xx_total",
	"http_5xx_total",
	"http_request_time_total_seconds",
}
var seriesMetricKeys = slices.Concat(seriesCounterKeys, []string{
	"runtime_heap_used_bytes",
	"jvm_heap_used_bytes",
	"process_cpu_usage",
	"host_cpu_usage",
	"host_memory_used_bytes",
	"host_memory_total_bytes",
	"host_disk_used_bytes",
	"host_disk_total_bytes",
})

// A nil ID list reads all polls; an empty non-nil list reads none. Internal
// callers may use an inclusive single timestamp to read the native latest point.
func seriesForPolls(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, ids []int64, retentionCutoff time.Time) (*Series, error) {
	if ids != nil && len(ids) == 0 {
		return &Series{Start: start.UTC(), End: end.UTC(), Points: []SeriesPoint{}}, nil
	}
	series := &Series{Start: start.UTC(), End: end.UTC()}
	err := readSeriesPoints(ctx, db, targetName, start, end, ids, retentionCutoff, func(point SeriesPoint) {
		series.Points = append(series.Points, point)
	})
	if err != nil {
		return nil, err
	}
	series.finishPoints()
	return series, nil
}

func readSeriesPoints(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, ids []int64, retentionCutoff time.Time, visit func(SeriesPoint)) error {
	previous := make(map[string]counterValue, len(seriesCounterKeys))
	var prevPoint pollRef
	return readSeriesPolls(ctx, db, targetName, start, end, ids, false, func(poll pollSamples) error {
		for _, key := range seriesCounterKeys {
			if poll.samples[key].kind != collector.MetricKindCounter {
				continue
			}
			if _, seen := previous[key]; seen {
				continue
			}
			baseline, err := previousCounterValue(ctx, db, targetName, start, key, retentionCutoff)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if err == nil {
				previous[key] = baseline
			}
		}
		// Also records this poll's counters, even when no baseline was found.
		if point, include := buildSeriesPointAfter(&poll, previous, start, prevPoint); include {
			prevPoint = pollRef{pollID: point.PollID, timestamp: point.Timestamp, hasPrev: true}
			visit(point)
		}
		return nil
	})
}

func readSeriesPolls(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, ids []int64, byID bool, visit func(pollSamples) error) error {
	from := `FROM polls p
JOIN targets t ON t.id = p.target_id
JOIN metric_samples ms ON ms.poll_id = p.id`
	pollFilter := ""
	order := "p.started_at, p.id, ms.id"
	args := []any{targetName, formatSortableTime(start), formatSortableTime(end)}
	if byID {
		order = "p.id, ms.id"
		// Drive the join by the selected poll rowids. With ordinary joins,
		// SQLite can scan the entire target/time range to test the ID list.
		from = `FROM polls p NOT INDEXED
CROSS JOIN targets t ON t.id = p.target_id
CROSS JOIN metric_samples ms ON ms.poll_id = p.id`
	}
	if ids != nil {
		pollFilter = "  AND p.id IN (" + sqlPlaceholders(len(ids)) + ")\n"
		for _, id := range ids {
			args = append(args, id)
		}
	}
	// Samples are independent within each poll. The largest sample ID
	// wins when the same key appears more than once.
	query := `
SELECT
  p.id,
  p.started_at,
  p.app_run_id,
  ms.metric_key,
  ms.metric_kind,
  ms.value,
  ms.unit
` + from + `
WHERE t.name = ?
  AND p.started_at >= ?
  AND p.started_at <= ?
` + pollFilter + `  AND ms.metric_key IN (` + sqlPlaceholders(len(seriesMetricKeys)) + `)
ORDER BY ` + order
	for _, key := range seriesMetricKeys {
		args = append(args, key)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("query series samples: %w", err)
	}
	defer rows.Close()

	var current *pollSamples

	for rows.Next() {
		var pollID int64
		var startedAtText, metricKey, metricKind string
		var appRunID sql.NullInt64
		var value float64
		var unit sql.NullString
		if err := rows.Scan(&pollID, &startedAtText, &appRunID, &metricKey, &metricKind, &value, &unit); err != nil {
			return fmt.Errorf("scan series sample: %w", err)
		}
		if current == nil || current.pollID != pollID {
			startedAt, err := parseStoredTime(startedAtText)
			if err != nil {
				return fmt.Errorf("parse series sample started_at: %w", err)
			}
			if current != nil {
				if err := visit(*current); err != nil {
					return err
				}
			}
			current = &pollSamples{
				pollID:          pollID,
				timestamp:       startedAt,
				storedTimestamp: startedAtText,
				samples:         make(map[string]sampleValue),
			}
			if appRunID.Valid {
				current.appRunID = &appRunID.Int64
			}
		}
		current.samples[metricKey] = sampleValue{kind: collector.MetricKind(metricKind), value: value, unit: unit.String}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate series samples: %w", err)
	}
	if current != nil {
		return visit(*current)
	}
	return nil
}

// appendPoll consumes and updates previous in poll order.
func (series *Series) appendPoll(poll pollSamples, previous map[string]counterValue) {
	var prev pollRef
	if n := len(series.Points); n > 0 {
		last := series.Points[n-1]
		prev = pollRef{pollID: last.PollID, timestamp: last.Timestamp, hasPrev: true}
	}
	if point, include := buildSeriesPointAfter(&poll, previous, series.Start, prev); include {
		series.Points = append(series.Points, point)
	}
}

func (series *Series) finishPoints() {
	if len(series.Points) > 0 {
		series.FirstPollID = series.Points[0].PollID
		latest := series.Points[len(series.Points)-1]
		clearPointIntervalMetadata(&latest)
		series.LatestPoint = &latest
	}
	setCurrentHostDisk(series)
}

func previousCounterValuesFrom(ctx context.Context, db seriesQuerier, targetName string, start time.Time, keys []string, retentionCutoff time.Time) (map[string]counterValue, error) {
	previous := make(map[string]counterValue, len(keys))
	for _, key := range keys {
		counter, err := previousCounterValue(ctx, db, targetName, start, key, retentionCutoff)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		previous[key] = counter
	}
	return previous, nil
}

func previousCounterValue(ctx context.Context, db seriesQuerier, targetName string, start time.Time, key string, retentionCutoff time.Time) (counterValue, error) {
	var pollID int64
	var appRunID sql.NullInt64
	var value float64
	var startedAtText string
	query := `
SELECT p.id, p.app_run_id, ms.value, p.started_at
FROM polls p
JOIN targets t ON t.id = p.target_id
JOIN metric_samples ms ON ms.poll_id = p.id
WHERE t.name = ?
  AND p.started_at < ?
  AND ms.metric_key = ?
  AND ms.metric_kind = ?
`
	args := []any{targetName, formatSortableTime(start), key, collector.MetricKindCounter}
	if !retentionCutoff.IsZero() {
		query += "  AND p.started_at >= ?\n"
		args = append(args, formatSortableTime(retentionCutoff))
	}
	query += `
ORDER BY p.started_at DESC, p.id DESC, ms.id DESC
LIMIT 1
`
	err := db.QueryRowContext(ctx, query, args...).Scan(&pollID, &appRunID, &value, &startedAtText)
	if err == sql.ErrNoRows {
		return counterValue{}, err
	}
	if err != nil {
		return counterValue{}, fmt.Errorf("query previous series sample %q: %w", key, err)
	}
	startedAt, err := parseStoredTime(startedAtText)
	if err != nil {
		return counterValue{}, fmt.Errorf("parse previous series sample %q started_at: %w", key, err)
	}
	counter := counterValue{pollID: pollID, timestamp: startedAt, value: value}
	if appRunID.Valid {
		counter.appRunID = &appRunID.Int64
	}
	return counter, nil
}

func setCurrentHostDisk(series *Series) {
	if series == nil {
		return
	}
	series.CurrentHostDisk = nil
	if len(series.Points) == 0 {
		return
	}
	series.CurrentHostDisk = currentHostDisk(series.Points[len(series.Points)-1])
}

func currentHostDisk(point SeriesPoint) *HostDiskCurrent {
	if point.HostDiskUsedBytes == nil || point.HostDiskTotalBytes == nil || point.HostDiskUsage == nil {
		return nil
	}
	return &HostDiskCurrent{
		UsedBytes:  *point.HostDiskUsedBytes,
		TotalBytes: *point.HostDiskTotalBytes,
		Usage:      *point.HostDiskUsage,
	}
}

type pollSamples struct {
	storedTimestamp string
	pollID          int64
	timestamp       time.Time
	appRunID        *int64
	samples         map[string]sampleValue
}

type sampleValue struct {
	unit  string
	kind  collector.MetricKind
	value float64
}

type counterValue struct {
	pollID    int64
	timestamp time.Time
	appRunID  *int64
	value     float64
}

type pollRef struct {
	pollID    int64
	timestamp time.Time
	hasPrev   bool
}

func (b *counterBaseline) record(prev counterValue, prevPoint pollRef) bool {
	if b.earliest.IsZero() || prev.timestamp.Before(b.earliest) {
		b.earliest = prev.timestamp
	}
	skipped := prevPoint.hasPrev && prev.pollID != prevPoint.pollID && prev.timestamp.Before(prevPoint.timestamp)
	if skipped && (b.skipped.IsZero() || prev.timestamp.Before(b.skipped)) {
		b.skipped = prev.timestamp
	}
	return skipped
}

func (b counterBaseline) extended(bucketStart time.Time, bucket time.Duration) bool {
	if !b.earliest.IsZero() && b.earliest.Before(bucketStart.Add(-bucket)) {
		return true
	}
	return !b.skipped.IsZero() && b.skipped.Before(bucketStart)
}

func clearPointIntervalMetadata(point *SeriesPoint) {
	point.RequestsExtended = false
	point.ErrorsExtended = false
	point.LatencyExtended = false
	point.baselines = counterBaselines{}
}

func buildSeriesPoint(poll *pollSamples, previous map[string]counterValue, start time.Time) (SeriesPoint, bool) {
	return buildSeriesPointAfter(poll, previous, start, pollRef{})
}

func buildSeriesPointAfter(poll *pollSamples, previous map[string]counterValue, start time.Time, prevPoint pollRef) (SeriesPoint, bool) {
	point := SeriesPoint{
		PollID:    poll.pollID,
		Timestamp: poll.timestamp,
		AppRunID:  poll.appRunID,
	}

	requestDelta := counterDelta(poll, previous, "http_requests_total")
	requestTimeDelta := counterDelta(poll, previous, "http_request_time_total_seconds")
	point.Requests = requestDelta
	point.HTTP404 = counterDelta(poll, previous, "http_404_total")
	point.HTTP4xx = counterDelta(poll, previous, "http_4xx_total")
	point.HTTP5xx = counterDelta(poll, previous, "http_5xx_total")
	if requestDelta != nil {
		point.RequestsExtended = point.baselines.requests.record(previous["http_requests_total"], prevPoint)
	}
	for _, item := range []struct {
		key   string
		delta *float64
	}{
		{"http_404_total", point.HTTP404},
		{"http_4xx_total", point.HTTP4xx},
		{"http_5xx_total", point.HTTP5xx},
	} {
		if item.delta != nil && point.baselines.errors.record(previous[item.key], prevPoint) {
			point.ErrorsExtended = true
		}
	}
	point.publicCoverage = publicCounterCoverage{
		paired4xx: requestDelta != nil && point.HTTP4xx != nil && matchingCounterBaseline(previous, "http_requests_total", "http_4xx_total"),
		paired5xx: requestDelta != nil && point.HTTP5xx != nil && matchingCounterBaseline(previous, "http_requests_total", "http_5xx_total"),
	}
	if requestDelta != nil && requestTimeDelta != nil && *requestDelta > 0 &&
		matchingCounterBaseline(previous, "http_requests_total", "http_request_time_total_seconds") {
		value := *requestTimeDelta / *requestDelta
		point.AverageLatencySeconds = &value
		point.baselines.latency = point.baselines.requests
		point.LatencyExtended = point.RequestsExtended
	}
	point.HeapUsedBytes = runtimeMemoryValue(poll)
	point.ProcessCPUUsage = gaugeValue(poll, "process_cpu_usage")
	point.cpuUnit = poll.samples["process_cpu_usage"].unit
	point.HostCPUUsage = gaugeValue(poll, "host_cpu_usage")
	point.HostMemoryUsedBytes = gaugeValue(poll, "host_memory_used_bytes")
	point.HostMemoryTotalBytes = gaugeValue(poll, "host_memory_total_bytes")
	point.HostMemoryUsage = usagePercentage(point.HostMemoryUsedBytes, point.HostMemoryTotalBytes)
	point.HostDiskUsedBytes = gaugeValue(poll, "host_disk_used_bytes")
	point.HostDiskTotalBytes = gaugeValue(poll, "host_disk_total_bytes")
	point.HostDiskUsage = usagePercentage(point.HostDiskUsedBytes, point.HostDiskTotalBytes)

	updatePreviousCounters(poll, previous)
	return point, !poll.timestamp.Before(start)
}

func usagePercentage(used, total *float64) *float64 {
	if used == nil || total == nil || *used < 0 || *total <= 0 || *used > *total {
		return nil
	}
	value := *used / *total
	return &value
}

func runtimeMemoryValue(poll *pollSamples) *float64 {
	if value := gaugeValue(poll, "runtime_heap_used_bytes"); value != nil {
		return value
	}
	return gaugeValue(poll, "jvm_heap_used_bytes")
}

func counterDelta(poll *pollSamples, previous map[string]counterValue, key string) *float64 {
	sample, ok := poll.samples[key]
	if !ok || sample.kind != collector.MetricKindCounter {
		return nil
	}
	previousSample, ok := previous[key]
	if !ok || !sameAppRun(previousSample.appRunID, poll.appRunID) {
		return nil
	}
	delta := sample.value - previousSample.value
	if delta < 0 {
		return nil
	}
	return &delta
}

func matchingCounterBaseline(previous map[string]counterValue, firstKey, secondKey string) bool {
	first, firstOK := previous[firstKey]
	second, secondOK := previous[secondKey]
	return firstOK && secondOK && first.pollID == second.pollID
}

func gaugeValue(poll *pollSamples, key string) *float64 {
	sample, ok := poll.samples[key]
	if !ok || sample.kind != collector.MetricKindGauge {
		return nil
	}
	value := sample.value
	return &value
}

func updatePreviousCounters(poll *pollSamples, previous map[string]counterValue) {
	for key, sample := range poll.samples {
		if sample.kind != collector.MetricKindCounter {
			continue
		}
		previous[key] = counterValue{pollID: poll.pollID, timestamp: poll.timestamp, appRunID: poll.appRunID, value: sample.value}
	}
}

func sameAppRun(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
