package collector

import (
	"context"
	"strings"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

const ActixMetricsSource = "actix-web-prom"

type ActixCollector struct{ nativeHTTPCollector }

func NewActixCollector(name, endpoint string, client *prometheus.Client) *ActixCollector {
	return &ActixCollector{nativeHTTPCollector{
		targetName: name, endpoint: endpoint, client: client, profile: actixProfile(),
	}}
}

func InspectActix(ctx context.Context, endpoint string, client *prometheus.Client) ([]string, []string, error) {
	return inspectNativeHTTP(ctx, endpoint, client, actixProfile())
}

func actixProfile() nativeHTTPProfile {
	return nativeHTTPProfile{
		source: ActixMetricsSource, requests: "actix_http_requests_total",
		duration: "actix_http_requests_duration_seconds", routeLabel: "endpoint",
		cold:             "Send a request to an instrumented Actix Web route, then verify the actix namespace and exclude the scrape path in actix-web-prom",
		validRouteMethod: validActixRouteMethod, requireScrapeExclusion: true, processMetrics: true,
	}
}

func validActixRouteMethod(route, method string) bool {
	// Actix preserves extension methods. The scrape and tuple limits bound
	// their size and cardinality along with the other labels.
	return validRustEndpoint(route) && method != "" && strings.IndexFunc(method, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("!#$%&'*+-.^`_|~", r))
	}) == -1
}
