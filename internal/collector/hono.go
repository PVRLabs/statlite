package collector

import (
	"context"
	"errors"
	"net/url"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

const HonoMetricsSource = "@hono/prometheus"

var ErrHonoIncompatible = errors.New("expected the @hono/prometheus histogram with method, route, status, and ok labels")

func honoProfile(endpoint string) nodeProfile {
	scrapeRoute := "/"
	if u, err := url.Parse(endpoint); err == nil && u.Path != "" {
		scrapeRoute = u.Path
	}
	return nodeProfile{
		source:       HonoMetricsSource,
		coldRuntime:  true,
		scopeWarning: "Hono unmatched-route traffic has not been observed. Counts cover only instrumented routes. Send a request to an unmatched URL to verify coverage.",
		httpStatus: func(labels []prometheus.Label) (string, bool, error) {
			var method, route, status, ok string
			for _, label := range labels {
				switch label.Name {
				case "method":
					method = label.Value
				case "route":
					route = label.Value
				case "ok":
					ok = label.Value
				case "status":
					status = label.Value
				}
			}
			if len(labels) != 4 || method == "" || route == "" || status == "" || (ok != "true" && ok != "false") {
				return "", false, ErrHonoIncompatible
			}
			if route == scrapeRoute {
				return "", false, nil
			}
			return status, route == "/*", nil
		},
	}
}

type HonoCollector struct{ nodeCollector }

func NewHonoCollector(targetName, endpoint string, client *prometheus.Client) *HonoCollector {
	return &HonoCollector{nodeCollector{targetName: targetName, endpoint: endpoint, client: client, profile: honoProfile(endpoint)}}
}

func InspectHono(ctx context.Context, endpoint string, client *prometheus.Client) (capabilities, warnings []string, err error) {
	capabilities, warnings, err = inspectNode(ctx, endpoint, client, honoProfile(endpoint))
	if errors.Is(err, errNodeIncompatible) {
		err = ErrHonoIncompatible
	}
	return capabilities, warnings, err
}
