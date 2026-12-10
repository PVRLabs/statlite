package inspect

import (
	"context"
	"fmt"
	"strings"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/prometheus"
	"github.com/pvrlabs/statlite/internal/urlshape"
)

// Laravel inspects an exact metrics endpoint for an explicitly selected Saimaz namespace.
func Laravel(ctx context.Context, endpoint, namespace string) (*Result, error) {
	return inspectPHP(ctx, endpoint, namespace, TargetLaravel, "Laravel", collector.InspectLaravel)
}

// Symfony inspects an exact metrics endpoint for an explicitly selected Artprima namespace.
func Symfony(ctx context.Context, endpoint, namespace string) (*Result, error) {
	return inspectPHP(ctx, endpoint, namespace, TargetSymfony, "Symfony", collector.InspectSymfony)
}

func inspectPHP(ctx context.Context, endpoint, namespace string, target TargetType, name string,
	probe func(context.Context, string, string, *prometheus.Client) ([]string, []string, error)) (*Result, error) {
	if !config.ValidPrometheusNamespace(namespace) {
		return nil, &Failure{Kind: FailureTypeUnavailable, Err: fmt.Errorf("typed %s inspection requires --prometheus-namespace with a valid exporter prefix", name)}
	}
	return inspectNativeExporter(ctx, endpoint, namespace, target, name, func(ctx context.Context, endpoint string, client *prometheus.Client) ([]string, []string, error) {
		return probe(ctx, endpoint, namespace, client)
	})
}

// Axum inspects an exact metrics endpoint for the default axum-prometheus families.
func Axum(ctx context.Context, endpoint string) (*Result, error) {
	return inspectNativeExporter(ctx, endpoint, "", TargetAxum, "Axum", collector.InspectAxum)
}

// Actix inspects an exact metrics endpoint for the actix-web-prom families.
func Actix(ctx context.Context, endpoint string) (*Result, error) {
	return inspectNativeExporter(ctx, endpoint, "", TargetActix, "Actix Web", collector.InspectActix)
}

func inspectNativeExporter(ctx context.Context, endpoint, namespace string, target TargetType, name string,
	probe func(context.Context, string, *prometheus.Client) ([]string, []string, error)) (*Result, error) {
	u, err := urlshape.ParseHTTP(endpoint)
	if err != nil {
		return nil, fmt.Errorf("%s metrics URL: %w", name, err)
	}
	if u.User != nil || strings.TrimSpace(endpoint) != endpoint {
		return nil, fmt.Errorf("%s metrics URL must exclude user information and surrounding whitespace", name)
	}
	client, err := prometheus.NewClient(defaultTimeout, collector.DirectRoutePrometheusLimits(), nil)
	if err != nil {
		return nil, &Failure{Kind: FailureIncomplete, Err: err}
	}
	caps, warnings, err := probe(ctx, endpoint, client)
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
	return &Result{TargetType: target, Endpoint: endpoint, PrometheusNamespace: namespace, Capabilities: caps, Warnings: warnings, Status: status}, nil
}
