package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The scan is the compatibility path if enumerating historical runs costs too
// many seeks, even when those runs have no polls in the requested window.
const dashboardSeekLimit = 3 * dashboardPollLimit

func dashboardPollIDs(ctx context.Context, db seriesQuerier, targetName string, start, end time.Time, bucket time.Duration) ([]int64, error) {
	var targetID int64
	err := db.QueryRowContext(ctx, "SELECT id FROM targets WHERE name = ?", targetName).Scan(&targetID)
	if errors.Is(err, sql.ErrNoRows) {
		return []int64{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find dashboard poll target: %w", err)
	}

	const pollIndex = " FROM polls INDEXED BY idx_polls_target_run_started_at WHERE target_id = ?"
	const runPolls = pollIndex + " AND app_run_id IS ?"
	const firstPoll = "SELECT id, started_at" + runPolls +
		" AND started_at >= ? AND started_at <= ? ORDER BY started_at, id LIMIT 1"
	const nextRun = "SELECT app_run_id" + pollIndex
	const runOrder = " ORDER BY app_run_id LIMIT 1"
	lower, upper := formatSortableTime(start), formatSortableTime(end)
	ids := make([]int64, 0)
	var run sql.NullInt64 // Visit the NULL run before enumerating known IDs.
	seeks := 0
	for {
		for from := lower; from <= upper; {
			if seeks+2 > dashboardSeekLimit {
				return scanDashboardPollIDs(ctx, db, targetName, start, end, bucket)
			}
			seeks++
			var firstID int64
			var stamp string
			err := db.QueryRowContext(ctx, firstPoll, targetID, run, from, upper).Scan(&firstID, &stamp)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("seek first dashboard poll: %w", err)
			}
			ts, err := parseStoredTime(stamp)
			if err != nil {
				return nil, fmt.Errorf("parse dashboard poll timestamp: %w", err)
			}
			// Both implicit UTC and legacy UTC timestamps sort inside the
			// bucket's whole-second bounds. Use the original text for the
			// window limits and ordering, including equal timestamp ties.
			bucketStart := formatSortableTime(clockBucketStart(ts, bucket))
			next := formatSortableTime(clockBucketStart(ts, bucket).Add(bucket))
			if stamp < bucketStart || stamp >= next {
				return scanDashboardPollIDs(ctx, db, targetName, start, end, bucket)
			}
			lastBound, comparison := next, "<"
			if upper < next {
				lastBound, comparison = upper, "<="
			}
			seeks++
			var lastID int64
			var lastStamp string
			err = db.QueryRowContext(ctx, "SELECT id, started_at"+runPolls+
				" AND started_at >= ? AND started_at "+comparison+" ? ORDER BY started_at DESC, id DESC LIMIT 1",
				targetID, run, stamp, lastBound).Scan(&lastID, &lastStamp)
			if err != nil {
				return nil, fmt.Errorf("seek last dashboard poll: %w", err)
			}
			lastTime, err := parseStoredTime(lastStamp)
			if err != nil {
				return nil, fmt.Errorf("parse dashboard poll timestamp: %w", err)
			}
			if clockBucketStart(lastTime, bucket) != clockBucketStart(ts, bucket) {
				return scanDashboardPollIDs(ctx, db, targetName, start, end, bucket)
			}
			ids = append(ids, firstID)
			if lastID != firstID {
				ids = append(ids, lastID)
			}
			if len(ids) > dashboardPollLimit {
				return nil, nil
			}
			from = next // Skip every empty bucket before the next actual poll.
		}

		if seeks == dashboardSeekLimit {
			return scanDashboardPollIDs(ctx, db, targetName, start, end, bucket)
		}
		seeks++
		if run.Valid {
			err = db.QueryRowContext(ctx, nextRun+" AND app_run_id > ?"+runOrder, targetID, run.Int64).Scan(&run)
		} else {
			err = db.QueryRowContext(ctx, nextRun+" AND app_run_id IS NOT NULL"+runOrder, targetID).Scan(&run)
		}
		if errors.Is(err, sql.ErrNoRows) {
			slices.Sort(ids)
			return ids, nil
		}
		if err != nil {
			return nil, fmt.Errorf("seek next dashboard poll run: %w", err)
		}
	}
}
