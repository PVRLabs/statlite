// Package overview classifies native polls into UTC hours on demand.
package overview

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/pvrlabs/statlite/internal/monitor"
	"github.com/pvrlabs/statlite/internal/storage"
)

type Snapshot struct {
	At   time.Time
	Rows []Row
}

type Row struct {
	Target   string
	Hours    [24]Hour
	LastHour Metrics
}

type Hour struct {
	Start, End time.Time
	InProgress bool
	Status     string
	Reasons    Reasons
	Metrics
}

type Reasons struct {
	Application, Dependency, Collection, Restart bool
	Errors, Latency, CPU, Memory, Disk, Missing  bool
}

type Metrics struct {
	Errors, Latency Ratio
}

// Ratio holds errors or seconds and only their matching request volume.
// A zero denominator means unavailable.
type Ratio struct {
	Total, Requests   float64
	Partial, Extended bool
}

func (r Ratio) Value() (float64, bool) {
	if r.Requests <= 0 || !finite(r.Requests) || !finite(r.Total) {
		return 0, false
	}
	value := r.Total / r.Requests
	if !finite(value) {
		return 0, false
	}
	return value, true
}

func finite(v float64) bool {
	return !math.IsInf(v, 0) && !math.IsNaN(v)
}

type PollReader interface {
	ReadOverview(ctx context.Context, target, restartEvent string, start, end, cutoff time.Time, visit func(storage.OverviewPoll)) error
}

// Read fixes target order and evaluation time for the entire snapshot.
// Each target releases the database connection before the next read.
func Read(ctx context.Context, store PollReader, targets []string, at, cutoff time.Time, cadence time.Duration) (*Snapshot, error) {
	if cadence <= 0 {
		return nil, fmt.Errorf("overview requires a positive polling interval")
	}
	result := &Snapshot{At: at.UTC(), Rows: make([]Row, len(targets))}
	for i, name := range targets {
		result.Rows[i].Target = name
	}
	for i := range result.Rows {
		row := &result.Rows[i]
		if err := row.read(ctx, store, result.At, cutoff, cadence); err != nil {
			return nil, fmt.Errorf("overview for %q: %w", row.Target, err)
		}
	}
	return result, nil
}

func (row *Row) read(ctx context.Context, store PollReader, at, cutoff time.Time, cadence time.Duration) error {
	start := at.Truncate(time.Hour).Add(-23 * time.Hour)
	rolling := at.Add(-time.Hour)
	var hours [24]window
	var last window
	var previous storage.OverviewPoll
	// Seed consecutive pressure readings across the oldest visible boundary.
	err := store.ReadOverview(ctx, row.Target, monitor.EventTypeRestartDetected, start.Add(-2*cadence), at, cutoff, func(p storage.OverviewPoll) {
		if !p.At.Before(start) {
			i := int(p.At.Sub(start) / time.Hour)
			h := &row.Hours[i]
			h.Reasons.observe(p, previous, cadence)
			hours[i].add(p, cadence)
			if !p.At.Before(rolling) && p.At.Before(at) {
				last.add(p, cadence)
			}
		}
		previous = p
	})
	if err != nil {
		return err
	}
	for i := range row.Hours {
		h := &row.Hours[i]
		h.Start = start.Add(time.Duration(i) * time.Hour)
		h.End = h.Start.Add(time.Hour)
		h.InProgress = i == 23
		end := h.End
		if h.InProgress {
			end = at
		}
		h.Metrics = hours[i].metrics(h.Start, end, cadence)
		h.Reasons.Missing = hours[i].usable.count == 0 || (!h.InProgress && hours[i].usable.insufficient(h.Start, end, cadence))
		h.classify()
	}
	row.LastHour = last.metrics(rolling, at, cadence)
	return nil
}

func negative(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "DOWN", "ERROR", "OUT_OF_SERVICE", "UNHEALTHY":
		return true
	}
	return false
}

func high(v *float64) bool { return v != nil && *v >= .9 && *v <= 1 }

func (r *Reasons) observe(p, prev storage.OverviewPoll, cadence time.Duration) {
	r.Application = r.Application || negative(p.Application)
	r.Dependency = r.Dependency || negative(p.Dependency)
	r.Collection = r.Collection || p.Failed
	r.Restart = r.Restart || p.Restart
	r.Errors = r.Errors || p.Errors != nil && *p.Errors > 0
	if gap := p.At.Sub(prev.At); gap > 0 && gap <= cadence+cadence/2 {
		r.CPU = r.CPU || high(p.CPU) && high(prev.CPU)
		r.Memory = r.Memory || high(p.Memory) && high(prev.Memory)
		r.Disk = r.Disk || high(p.Disk) && high(prev.Disk)
	}
}

func (h *Hour) classify() {
	r := &h.Reasons
	r.Latency = h.Latency.Requests >= 20 && h.Latency.Total > h.Latency.Requests
	switch {
	case r.Application || r.Dependency:
		h.Status = "red"
	case r.Collection || r.Restart || r.Errors || r.Latency || r.CPU || r.Memory || r.Disk:
		h.Status = "yellow"
	case r.Missing:
		h.Status = "gray"
	default:
		h.Status = "green"
	}
}

type evidence struct {
	first, last time.Time
	count       int
	gap         bool
}

func (e *evidence) add(at time.Time, cadence time.Duration) {
	if e.count == 0 {
		e.first = at
	} else if at.Sub(e.last) > 2*cadence {
		e.gap = true
	}
	e.last = at
	e.count++
}

func (e evidence) insufficient(start, end time.Time, cadence time.Duration) bool {
	return e.count == 0 || time.Duration(e.count)*cadence < end.Sub(start)*4/5 ||
		e.gap || e.first.Sub(start) > 2*cadence || end.Sub(e.last) > 2*cadence
}

type window struct {
	usable          evidence
	errors, latency matched
}

type matched struct {
	ratio    Ratio
	coverage evidence
}

func (w *window) add(p storage.OverviewPoll, cadence time.Duration) {
	if p.HasSamples || strings.TrimSpace(p.Application) != "" || strings.TrimSpace(p.Dependency) != "" {
		w.usable.add(p.At, cadence)
	}
	w.errors.add(p, p.Errors, p.ErrorsMatched && p.Errors != nil && p.Requests != nil && *p.Errors <= *p.Requests, cadence)
	w.latency.add(p, p.Duration, p.DurationMatched, cadence)
}

func (m *matched) add(p storage.OverviewPoll, delta *float64, paired bool, cadence time.Duration) {
	span := p.At.Sub(p.Baseline)
	if !paired || p.Requests == nil || delta == nil || span <= 0 || (*p.Requests == 0 && *delta != 0) {
		m.ratio.Partial = true
		return
	}
	m.coverage.add(p.At, cadence)
	m.ratio.Requests += *p.Requests
	m.ratio.Total += *delta
	if span > cadence+cadence/2 {
		m.ratio.Extended = true
	}
}

func (m matched) result(start, end time.Time, cadence time.Duration) Ratio {
	if _, ok := m.ratio.Value(); !ok {
		return Ratio{}
	}
	// Even when the hour qualifies as healthy, a missing matched
	// interval makes the displayed value partial.
	m.ratio.Partial = m.ratio.Partial || m.ratio.Extended ||
		m.coverage.insufficient(start, end, cadence) ||
		time.Duration(m.coverage.count)*cadence < end.Sub(start).Truncate(cadence)
	return m.ratio
}

func (w window) metrics(start, end time.Time, cadence time.Duration) Metrics {
	return Metrics{Errors: w.errors.result(start, end, cadence), Latency: w.latency.result(start, end, cadence)}
}
