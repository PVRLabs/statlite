package collector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

const SymfonyMetricsSource = "artprima"

const symfonyCold = "Verify APCu is enabled in the serving PHP pool, send a request to an instrumented Symfony route, then check the namespace and action=all histogram at the metrics URL"

var symfonyResponseFamilies = [...]string{
	"_http_2xx_responses_total", "_http_3xx_responses_total",
	"_http_4xx_responses_total", "_http_5xx_responses_total",
}

type SymfonyCollector struct {
	targetName, endpoint, namespace string
	client                          *prometheus.Client
	mu                              sync.Mutex
	previous                        symfonyScrape
}

type symfonyScrape struct {
	duration    prometheusDuration
	badSum      bool
	responses   [4]float64
	hasResponse [4]bool
	badResponse [4]bool
}

func NewSymfonyCollector(name, endpoint, namespace string, client *prometheus.Client) *SymfonyCollector {
	return &SymfonyCollector{targetName: name, endpoint: endpoint, namespace: namespace, client: client}
}

func (c *SymfonyCollector) Collect(ctx context.Context) (*CollectionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	result := &CollectionResult{
		TargetName: c.targetName, MetricsSource: SymfonyMetricsSource,
		TracksCounterContinuity: true, PollStartedAt: time.Now().UTC(),
	}
	defer func() { result.PollFinishedAt = time.Now().UTC() }()

	s, err := scrapeSymfony(ctx, c.endpoint, c.namespace, c.client)
	if err != nil || !s.duration.hasCount {
		c.previous = symfonyScrape{}
		result.CounterContinuityBreak = true
		if err != nil {
			result.addEvent(EventSeverityError, "native_http_unavailable", "", err.Error())
			return result, err
		}
		result.addEvent(EventSeverityWarning, "native_http_requests_unavailable", "http_requests_total", symfonyCold)
		return result, nil
	}

	result.addSample("http_requests_total", MetricKindCounter, s.duration.count, "requests")
	for i, key := range []string{"http_4xx_total", "http_5xx_total"} {
		if !s.badResponse[i+2] && (s.hasResponse[i+2] || s.reconciled()) {
			result.addSample(key, MetricKindCounter, s.responses[i+2], "requests")
		}
	}

	previous := c.previous
	c.previous = s
	result.CounterContinuityBreak = !s.follows(previous)
	if !s.reconciled() || (previous.reconciled() && result.CounterContinuityBreak) {
		result.addEvent(EventSeverityWarning, "symfony_response_continuity", "http_requests_total", "Artprima response counts lost continuity or did not match the response histogram")
	}

	if s.hasLatency() && (result.CounterContinuityBreak || !previous.hasLatency() ||
		(s.duration.sum >= previous.duration.sum &&
			(s.duration.count > previous.duration.count || s.duration.sum == previous.duration.sum))) {
		result.addSample("http_request_time_total_seconds", MetricKindCounter, s.duration.sum, "seconds")
	} else {
		c.previous.badSum = true
		result.addEvent(EventSeverityWarning, "native_http_latency_unavailable", "http_request_time_total_seconds", nativeHTTPLatency)
	}
	return result, nil
}

func (s symfonyScrape) hasLatency() bool {
	return s.duration.hasCount && s.duration.hasSum && !s.badSum &&
		(s.duration.count > 0 || s.duration.sum == 0)
}

// Artprima writes the response group and the histogram separately. Use the
// success and redirect groups as cross-checks without publishing new metrics.
func (s symfonyScrape) reconciled() bool {
	var total float64
	for i, count := range s.responses {
		if s.badResponse[i] {
			return false
		}
		total += count
	}
	return s.duration.hasCount && total == s.duration.count
}

func (s symfonyScrape) follows(previous symfonyScrape) bool {
	if !s.reconciled() || !previous.reconciled() {
		return false
	}
	for i, count := range s.responses {
		// The stock exporter writes a group only on its first response.
		// A missing group is zero in a reconciled snapshot, but a newly
		// positive group has no proven registry continuity.
		if count < previous.responses[i] ||
			(previous.hasResponse[i] && !s.hasResponse[i]) ||
			(!previous.hasResponse[i] && count > 0) {
			return false
		}
	}
	return true
}

func scrapeSymfony(ctx context.Context, endpoint, namespace string, client *prometheus.Client) (symfonyScrape, error) {
	var s symfonyScrape
	if client == nil {
		return s, errors.New("Artprima requires a metrics client")
	}
	histogram := namespace + "_request_durations_histogram_seconds"
	countFamily, sumFamily := histogram+"_count", histogram+"_sum"
	var otherSamples bool
	stats, err := client.Scrape(ctx, endpoint, func(sample prometheus.Sample) error {
		if sample.Name == "php_info" {
			return nil
		}
		otherSamples = true
		if len(sample.Labels) != 1 || sample.Labels[0].Name != "action" || sample.Labels[0].Value != "all" {
			return nil
		}
		switch sample.Name {
		case countFamily:
			if !s.duration.accept(true, sample.Value) {
				return fmt.Errorf("%w: invalid or duplicate Artprima histogram count", errSymfonyIncompatible)
			}
		case sumFamily:
			s.badSum = !s.duration.accept(false, sample.Value) || s.badSum
		default:
			for i, suffix := range symfonyResponseFamilies {
				if sample.Name != namespace+suffix {
					continue
				}
				if s.hasResponse[i] || !validPrometheusCount(sample.Value) {
					s.badResponse[i] = true
				} else {
					s.responses[i] = sample.Value
				}
				s.hasResponse[i] = true
				break
			}
		}
		return nil
	})
	if err != nil {
		return s, fmt.Errorf("scraping Artprima metrics: %w", err)
	}
	if !s.duration.hasCount && (otherSamples || (stats.Samples == 0 && stats.HasMetadata)) {
		return s, errSymfonyIncompatible
	}
	return s, nil
}

var errSymfonyIncompatible = errors.New("expected Artprima response histogram count with the configured namespace and action=all")

func InspectSymfony(ctx context.Context, endpoint, namespace string, client *prometheus.Client) ([]string, []string, error) {
	s, err := scrapeSymfony(ctx, endpoint, namespace, client)
	if err != nil {
		return nil, nil, err
	}
	if !s.duration.hasCount {
		return nil, []string{symfonyCold}, nil
	}
	caps := []string{"metrics", "requests"}
	var warnings []string
	if s.reconciled() {
		caps = append(caps, "http_4xx", "http_5xx")
	} else {
		warnings = append(warnings, "Artprima response counts do not match the response histogram")
	}
	if s.hasLatency() {
		caps = append(caps, "latency")
	} else {
		warnings = append(warnings, nativeHTTPLatency)
	}
	return caps, warnings, nil
}
