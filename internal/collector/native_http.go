package collector

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

type nativeHTTPProfile struct {
	source, requests, duration, routeLabel string
	cold                                   string
	validRouteMethod                       func(route, method string) bool
	requireScrapeExclusion, processMetrics bool
}

type nativeHTTPCollector struct {
	targetName, endpoint string
	client               *prometheus.Client
	profile              nativeHTTPProfile
	mu                   sync.Mutex
	previous             requestBaseline
	previousSums         map[string]float64
	process              prometheusProcessBaseline
}

type nativeHTTPScrape struct {
	requests         map[string]httpRequestTuple
	durations        map[string]prometheusDuration
	totals           prometheusRequestTotals
	badDuration      bool
	hasRequestFamily bool
	process          prometheusProcess
}

var errNativeHTTPIncompatible = errors.New("expected exporter HTTP request counter with the selected family and exact route, method and status labels")

func IsNativeHTTPIncompatible(err error) bool {
	return errors.Is(err, errNativeHTTPIncompatible) || errors.Is(err, errSymfonyIncompatible)
}

const nativeHTTPCold = "Send a request to an instrumented application route, then verify the exporter namespace and cumulative HTTP metrics at the scrape URL"
const nativeHTTPOnlyScrapes = "Only the metrics route has been observed. Send a request to an instrumented application route to verify HTTP metrics"
const nativeHTTPLatency = "HTTP duration samples do not match the completed response tuples or lost continuity"

func (c *nativeHTTPCollector) Collect(ctx context.Context) (*CollectionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := &CollectionResult{
		TargetName: c.targetName, MetricsSource: c.profile.source,
		TracksCounterContinuity: true, PollStartedAt: time.Now().UTC(),
	}
	defer func() { result.PollFinishedAt = time.Now().UTC() }()
	s, err := scrapeNativeHTTP(ctx, c.endpoint, c.client, c.profile)
	if err != nil {
		c.previous, c.previousSums, c.process = requestBaseline{}, nil, prometheusProcessBaseline{}
		result.CounterContinuityBreak = true
		result.addEvent(EventSeverityError, "native_http_unavailable", "", err.Error())
		return result, err
	}
	previousProcess := c.process
	if c.profile.processMetrics {
		cpuBaseline := previousProcess
		if start := s.process.startTime(result.PollStartedAt); start != nil && cpuBaseline.at.Before(start.Add(time.Second)) {
			cpuBaseline = prometheusProcessBaseline{}
		}
		c.process = s.process.emit(result, cpuBaseline, result.PollStartedAt)
	}
	if len(s.requests) == 0 {
		result.CounterContinuityBreak = true
		c.previous, c.previousSums = requestBaseline{}, nil
		warning := c.profile.coldWarning()
		if s.hasRequestFamily {
			warning = nativeHTTPOnlyScrapes
		}
		result.addEvent(EventSeverityWarning, "native_http_requests_unavailable", "http_requests_total", warning)
		return result, nil
	}
	s.totals.emit(result)
	current := requestBaseline{scope: c.profile.requests, identity: c.process.identity, tuples: s.requests}
	// These Rust registries retain label tuples for the process lifetime.
	// Start time has one-second precision, so wait until a prior poll beyond
	// that first second before trusting it to distinguish process generations.
	sameProcess := result.ProcessStartTime != nil && current.identity == c.previous.identity &&
		!previousProcess.at.Before(result.ProcessStartTime.Add(time.Second))
	result.CounterContinuityBreak = c.previous.breaksContinuity(current, sameProcess)
	total, sums, valid := s.durationTotal()
	if valid && !result.CounterContinuityBreak {
		for key, old := range c.previousSums {
			sum := sums[key]
			if sum < old || (current.tuples[key].count == c.previous.tuples[key].count && sum != old) {
				valid = false
				break
			}
		}
	}
	c.previous, c.previousSums = current, nil
	if valid {
		c.previousSums = sums
		result.addSample("http_request_time_total_seconds", MetricKindCounter, total, "seconds")
	} else {
		result.addEvent(EventSeverityWarning, "native_http_latency_unavailable", "http_request_time_total_seconds", nativeHTTPLatency)
	}
	return result, nil
}

func scrapeNativeHTTP(ctx context.Context, endpoint string, client *prometheus.Client, p nativeHTTPProfile) (*nativeHTTPScrape, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	scrapeRoute := strings.TrimPrefix(u.Path, "/")
	if client == nil {
		return nil, errors.New("exporter requires a metrics client")
	}
	s := &nativeHTTPScrape{
		requests:  make(map[string]httpRequestTuple),
		durations: make(map[string]prometheusDuration),
	}
	onlyProcess := true
	stats, err := client.Scrape(ctx, endpoint, func(sample prometheus.Sample) error {
		switch sample.Name {
		case p.requests, p.duration + "_count", p.duration + "_sum":
			onlyProcess = false
			return s.accept(sample, p, scrapeRoute)
		}
		if !p.processMetrics || (!s.process.accept(sample) && !strings.HasPrefix(sample.Name, "process_")) {
			onlyProcess = false
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scraping %s metrics: %w", p.source, err)
	}
	if (stats.Samples > 0 || stats.HasMetadata) && !s.hasRequestFamily &&
		!(p.processMetrics && onlyProcess && s.process.startTime(time.Now()) != nil) {
		return nil, errNativeHTTPIncompatible
	}
	return s, nil
}

func (p nativeHTTPProfile) coldWarning() string {
	if p.cold != "" {
		return p.cold
	}
	return nativeHTTPCold
}

func (s *nativeHTTPScrape) accept(sample prometheus.Sample, p nativeHTTPProfile, scrapeRoute string) error {
	var route, method, status string
	var hasMethod bool
	for _, label := range sample.Labels {
		switch label.Name {
		case p.routeLabel:
			route = label.Value
		case "method":
			method, hasMethod = label.Value, true
		case "status":
			status = label.Value
		}
	}
	code, grouped, valid := prometheusHTTPStatus(status)
	valid = valid && !grouped && len(sample.Labels) == 3 && route != "" && hasMethod
	if p.validRouteMethod != nil {
		valid = valid && p.validRouteMethod(route, method)
	} else {
		valid = valid && method != ""
	}
	if sample.Name == p.requests {
		if !valid || !validPrometheusCount(sample.Value) {
			return fmt.Errorf("%w: invalid HTTP request tuple", errNativeHTTPIncompatible)
		}
		s.hasRequestFamily = true
	}
	if valid && strings.TrimPrefix(route, "/") == scrapeRoute {
		if p.requireScrapeExclusion {
			return fmt.Errorf("%w: exporter recorded the metrics route; exclude it in the middleware", errNativeHTTPIncompatible)
		}
		return nil
	}
	key := prometheusTupleKey(sample.Labels)
	if sample.Name == p.requests {
		if _, exists := s.requests[key]; exists || len(s.requests) == maxPrometheusHTTPTuples ||
			!s.totals.add(sample.Value, code, false) {
			return fmt.Errorf("%w: duplicate or excessive HTTP request tuple", errNativeHTTPIncompatible)
		}
		s.requests[key] = httpRequestTuple{count: sample.Value, code: code}
		return nil
	}
	duration, exists := s.durations[key]
	if !valid || (!exists && len(s.durations) == maxPrometheusHTTPTuples) ||
		!duration.accept(sample.Name == p.duration+"_count", sample.Value) {
		s.badDuration = true
		return nil
	}
	s.durations[key] = duration
	return nil
}

func (s *nativeHTTPScrape) durationTotal() (float64, map[string]float64, bool) {
	if s.badDuration || len(s.requests) != len(s.durations) || len(s.requests) == 0 {
		return 0, nil, false
	}
	keys := make([]string, 0, len(s.requests))
	for key, request := range s.requests {
		duration := s.durations[key]
		if !duration.hasCount || !duration.hasSum || duration.count != request.count ||
			(duration.count == 0 && duration.sum != 0) {
			return 0, nil, false
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	sums := make(map[string]float64, len(keys))
	var total float64
	for _, key := range keys {
		sum := s.durations[key].sum
		sums[key] = sum
		total += sum
	}
	return total, sums, finiteNonnegative(total)
}

func inspectNativeHTTP(ctx context.Context, endpoint string, client *prometheus.Client, profile nativeHTTPProfile) ([]string, []string, error) {
	s, err := scrapeNativeHTTP(ctx, endpoint, client, profile)
	if err != nil {
		return nil, nil, err
	}
	if len(s.requests) == 0 {
		if s.hasRequestFamily {
			return []string{"metrics"}, []string{nativeHTTPOnlyScrapes}, nil
		}
		return nil, []string{profile.coldWarning()}, nil
	}
	caps := []string{"metrics", "requests", "http_4xx", "http_5xx", "http_404"}
	if s.process.startTime(time.Now()) != nil && s.process.cpu.valid {
		caps = append(caps, "process_cpu_usage")
	}
	if _, _, valid := s.durationTotal(); valid {
		return append(caps, "latency"), nil, nil
	}
	return caps, []string{nativeHTTPLatency}, nil
}
