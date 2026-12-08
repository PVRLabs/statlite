package collector

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

const AxumMetricsSource = "axum-prometheus"

type AxumCollector struct{ nativeHTTPCollector }

func NewAxumCollector(name, endpoint string, client *prometheus.Client) *AxumCollector {
	return &AxumCollector{nativeHTTPCollector{
		targetName: name, endpoint: endpoint, client: client, profile: axumProfile(),
	}}
}

func InspectAxum(ctx context.Context, endpoint string, client *prometheus.Client) ([]string, []string, error) {
	return inspectNativeHTTP(ctx, endpoint, client, axumProfile())
}

func axumProfile() nativeHTTPProfile {
	return nativeHTTPProfile{
		source: AxumMetricsSource, requests: "axum_http_requests_total",
		duration: "axum_http_requests_duration_seconds", routeLabel: "endpoint",
		cold:             "Send a request to an instrumented Axum route, then verify the default axum-prometheus HTTP families and ignored scrape path",
		validRouteMethod: validAxumRouteMethod, requireScrapeExclusion: true, processMetrics: true,
	}
}

func validRustEndpoint(route string) bool {
	// Exposition cannot distinguish a literal route from a raw request path.
	return route == "__unmatched__" || (strings.HasPrefix(route, "/") &&
		utf8.ValidString(route) && !strings.ContainsAny(route, "?#") &&
		!strings.ContainsFunc(route, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }))
}

func validAxumRouteMethod(route, method string) bool {
	if !validRustEndpoint(route) {
		return false
	}
	switch method {
	case "GET", "HEAD", "POST", "PUT", "DELETE", "CONNECT", "OPTIONS", "TRACE", "PATCH", "":
		return true
	default:
		return false
	}
}
