package inspect

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/prometheus"
	"github.com/pvrlabs/statlite/internal/urlshape"
)

// Laravel inspects an exact metrics endpoint for an explicitly selected Saimaz namespace.
func Laravel(ctx context.Context, endpoint, namespace string) (*Result, error) {
	if !config.ValidPrometheusNamespace(namespace) {
		return nil, &Failure{Kind: FailureTypeUnavailable, Err: errors.New("typed Laravel inspection requires --prometheus-namespace with a valid exporter prefix")}
	}
	u, err := urlshape.ParseHTTP(endpoint)
	if err != nil {
		return nil, fmt.Errorf("Laravel metrics URL: %w", err)
	}
	if u.User != nil || strings.TrimSpace(endpoint) != endpoint {
		return nil, errors.New("Laravel metrics URL must exclude user information and surrounding whitespace")
	}
	client, err := prometheus.NewClient(defaultTimeout, collector.DirectRoutePrometheusLimits(), nil)
	if err != nil {
		return nil, &Failure{Kind: FailureIncomplete, Err: err}
	}
	caps, warnings, err := collector.InspectLaravel(ctx, endpoint, namespace, client)
	if err != nil {
		if collector.IsNativeHTTPIncompatible(err) {
			return nil, &Failure{Kind: FailureIncompatible, Err: err}
		}
		return nil, prometheusInspectionFailure(err)
	}
	status := CompatibilityCompatible
	if len(warnings) != 0 {
		status = CompatibilityPartial
	}
	return &Result{TargetType: TargetLaravel, Endpoint: endpoint, PrometheusNamespace: namespace, Capabilities: caps, Warnings: warnings, Status: status}, nil
}
