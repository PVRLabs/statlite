package collector

import (
	"context"
	"errors"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

const LaravelMetricsSource = "saimaz"

type LaravelCollector struct{ nativeHTTPCollector }

func NewLaravelCollector(name, endpoint, namespace string, client *prometheus.Client) *LaravelCollector {
	return &LaravelCollector{nativeHTTPCollector{
		targetName: name, endpoint: endpoint, client: client, profile: laravelProfile(namespace),
	}}
}

func laravelProfile(namespace string) nativeHTTPProfile {
	return nativeHTTPProfile{
		source: LaravelMetricsSource, requests: namespace + "_http_requests_total",
		duration: namespace + "_http_request_duration_seconds", routeLabel: "route",
	}
}

func InspectLaravel(ctx context.Context, endpoint, namespace string, client *prometheus.Client) ([]string, []string, error) {
	return inspectNativeHTTP(ctx, endpoint, client, laravelProfile(namespace))
}

func IsNativeHTTPIncompatible(err error) bool {
	return errors.Is(err, errNativeHTTPIncompatible)
}
