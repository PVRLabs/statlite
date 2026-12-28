package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// OverviewPoll is a native observation. Nil deltas lack a valid baseline.
type OverviewPoll struct {
	At                             time.Time
	Failed, Restart, HasSamples    bool
	Application, Dependency        string
	CPU, Memory, Disk              *float64
	Requests, Errors, Duration     *float64
	ErrorsMatched, DurationMatched bool
	Baseline                       time.Time
}

// Keep one row per attempt, including polls without samples. Built-in
// collectors emit at most one normalized sample per overview key per poll.
// MAX pivots those samples into columns. SQLite does not enforce uniqueness.
const overviewQuery = `
SELECT p.id, p.started_at, p.app_run_id, p.status='error',
 coalesce(p.health_status,''), coalesce(p.db_health_status,''),
 EXISTS(SELECT 1 FROM collector_events e WHERE e.poll_id=p.id AND e.event_type=?),
 count(m.id)>0,
 max(CASE WHEN m.metric_kind='counter' AND m.metric_key='http_requests_total' THEN m.value END),
 max(CASE WHEN m.metric_kind='counter' AND m.metric_key='http_5xx_total' THEN m.value END),
 max(CASE WHEN m.metric_kind='counter' AND m.metric_key='http_request_time_total_seconds' THEN m.value END),
 max(CASE WHEN m.metric_kind='gauge' AND m.metric_key='host_cpu_usage' THEN m.value END),
 max(CASE WHEN m.metric_kind='gauge' AND m.metric_key='host_memory_used_bytes' THEN m.value END),
 max(CASE WHEN m.metric_kind='gauge' AND m.metric_key='host_memory_total_bytes' THEN m.value END),
 max(CASE WHEN m.metric_kind='gauge' AND m.metric_key='host_disk_used_bytes' THEN m.value END),
 max(CASE WHEN m.metric_kind='gauge' AND m.metric_key='host_disk_total_bytes' THEN m.value END)
FROM polls p LEFT JOIN metric_samples m ON m.poll_id=p.id
WHERE p.target_id=(SELECT id FROM targets WHERE name=?)
 AND p.started_at>=? AND p.started_at<=?
GROUP BY p.started_at,p.id ORDER BY p.started_at,p.id`

// ReadOverview streams retained polls in a single target read transaction.
// The visitor must not issue queries on the store's single connection.
func (s *Store) ReadOverview(ctx context.Context, target, restartEvent string, start, end, cutoff time.Time, visit func(OverviewPoll)) error {
	if start.Before(cutoff) {
		start = cutoff
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, overviewQuery, restartEvent, target, formatSortableTime(start), formatSortableTime(end))
	if err != nil {
		return fmt.Errorf("query overview: %w", err)
	}
	defer rows.Close()
	const requests = "http_requests_total"
	const errors = "http_5xx_total"
	const duration = "http_request_time_total_seconds"
	previous := make(map[string]counterValue, 3)
	poll := pollSamples{samples: make(map[string]sampleValue, 3)}
	// Only look behind the scan for counters actually encountered, and
	// never seed from earlier history after a run transition.
	seed := true
	var seen bool
	for rows.Next() {
		var o OverviewPoll
		var stamp string
		var run sql.NullInt64
		var req, fail, seconds sql.NullFloat64

		var mem, totalMem, disk, totalDisk *float64
		if err := rows.Scan(&poll.pollID, &stamp, &run, &o.Failed, &o.Application, &o.Dependency, &o.Restart, &o.HasSamples,
			&req, &fail, &seconds,
			&o.CPU, &mem, &totalMem, &disk, &totalDisk); err != nil {
			return fmt.Errorf("scan overview: %w", err)
		}
		o.At, err = parseStoredTime(stamp)
		if err != nil {
			return fmt.Errorf("overview timestamp: %w", err)
		}
		o.Memory = usagePercentage(mem, totalMem)
		o.Disk = usagePercentage(disk, totalDisk)
		poll.timestamp = o.At
		var id *int64
		if run.Valid {
			id = &run.Int64
		}
		if seen && !sameAppRun(poll.appRunID, id) {
			clear(previous)
			seed = false
		}
		seen = true
		poll.appRunID = id
		clear(poll.samples)
		setValidCounter(poll.samples, requests, req)
		setValidCounter(poll.samples, errors, fail)
		setValidCounter(poll.samples, duration, seconds)
		if seed {
			for key := range poll.samples {
				if _, ok := previous[key]; ok {
					continue
				}
				v, e := previousCounterValue(ctx, tx, target, start, key, cutoff)
				if e != nil && e != sql.ErrNoRows {
					return e
				}
				if e == nil {
					previous[key] = v
				}
			}
		}
		o.Requests = counterDelta(&poll, previous, requests)
		o.Errors = counterDelta(&poll, previous, errors)
		o.Duration = counterDelta(&poll, previous, duration)
		o.Baseline = previous[requests].timestamp
		o.ErrorsMatched = matchingCounterBaseline(previous, requests, errors)
		o.DurationMatched = matchingCounterBaseline(previous, requests, duration)
		updatePreviousCounters(&poll, previous)
		visit(o)
	}
	return rows.Err()
}
