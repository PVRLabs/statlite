package app

// This file builds monitor managers and target collectors from loaded config.

import (
	"fmt"
	"net/url"
	"path"
	"time"

	"github.com/pvrlabs/statlite/internal/collector"
	"github.com/pvrlabs/statlite/internal/config"
	"github.com/pvrlabs/statlite/internal/monitor"
	"github.com/pvrlabs/statlite/internal/prometheus"
	"github.com/pvrlabs/statlite/internal/storage"
)

func NewMonitorManager(targets []config.TargetConfig, store *storage.Store, timeout, interval time.Duration) (*monitor.Manager, error) {
	managedTargets := make([]monitor.ManagedTarget, 0, len(targets))
	for _, target := range targets {
		targetCollector, err := newCollector(target, timeout)
		if err != nil {
			return nil, fmt.Errorf("%s: collector: %w", target.Name, err)
		}
		mon, err := monitor.New(target.Name, targetCollector, store, interval)
		if err != nil {
			return nil, fmt.Errorf("%s: monitor: %w", target.Name, err)
		}
		display := target.DisplayMetadata()
		managedTargets = append(managedTargets, monitor.ManagedTarget{
			Metadata: monitor.TargetMetadata{
				Name:           display.Name,
				Type:           display.Type,
				Endpoint:       display.Endpoint,
				EndpointSource: display.EndpointSource,
			},
			Monitor: mon,
		})
	}
	return monitor.NewManager(managedTargets)
}

func newCollector(target config.TargetConfig, timeout time.Duration) (monitor.Collector, error) {
	switch target.Type {
	case "", config.TargetTypeSpring:
		return newSpringCollector(target, timeout)
	case config.TargetTypeStatliteMetrics:
		return newStatliteMetricsCollector(target, timeout)
	case config.TargetTypeMicronaut:
		return newMicronautCollector(target, timeout)
	case config.TargetTypeLaravel, config.TargetTypeSymfony, config.TargetTypeAxum, config.TargetTypeActix:
		client, err := prometheus.NewClient(timeout, collector.DirectRoutePrometheusLimits(), prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("%s metrics client: %w", target.Type, err)
		}
		if target.Type == config.TargetTypeAxum {
			return collector.NewAxumCollector(target.Name, target.URL, client), nil
		}
		if target.Type == config.TargetTypeActix {
			return collector.NewActixCollector(target.Name, target.URL, client), nil
		}
		if target.Type == config.TargetTypeSymfony {
			return collector.NewSymfonyCollector(target.Name, target.URL, target.PrometheusNamespace, client), nil
		}
		return collector.NewLaravelCollector(target.Name, target.URL, target.PrometheusNamespace, client), nil
	case config.TargetTypeDjango:
		client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("django metrics client: %w", err)
		}
		return collector.NewDjangoCollector(target.Name, target.URL, target.DjangoMetricsMode, client), nil
	case config.TargetTypeFlask:
		client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("flask metrics client: %w", err)
		}
		return collector.NewFlaskCollector(target.Name, target.URL, client), nil
	case config.TargetTypeFastify:
		client, err := prometheus.NewClient(timeout, collector.DirectRoutePrometheusLimits(), prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("fastify metrics client: %w", err)
		}
		return collector.NewFastifyCollector(target.Name, target.URL, client), nil
	case config.TargetTypeHono:
		client, err := prometheus.NewClient(timeout, collector.DirectRoutePrometheusLimits(), prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("hono metrics client: %w", err)
		}
		return collector.NewHonoCollector(target.Name, target.URL, client), nil
	case config.TargetTypeExpress:
		client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("express metrics client: %w", err)
		}
		return collector.NewExpressCollector(target.Name, target.URL, client), nil
	case config.TargetTypeFastAPI:
		client, err := prometheus.NewClient(timeout, collector.DirectRoutePrometheusLimits(), prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("fastapi metrics client: %w", err)
		}
		return collector.NewFastAPICollector(target.Name, target.URL, client), nil
	case config.TargetTypeTraefik:
		client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("traefik metrics client: %w", err)
		}
		return collector.NewTraefikCollector(target.Name, target.URL, target.Service, client), nil
	case config.TargetTypeCaddy:
		client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("caddy metrics client: %w", err)
		}
		return collector.NewCaddyCollector(target.Name, target.URL, target.Host, target.Server, client), nil
	case config.TargetTypeQuarkus:
		return newQuarkusCollector(target, timeout)
	default:
		return nil, fmt.Errorf("unsupported target type %q", target.Type)
	}
}

func newSpringCollector(target config.TargetConfig, timeout time.Duration) (monitor.Collector, error) {
	var auth *collector.BasicAuth
	if target.Auth != nil {
		auth = &collector.BasicAuth{
			Username: target.Auth.Username,
			Password: target.Auth.Password,
		}
	}
	actuatorClient, err := collector.NewActuatorClient(target.URL, timeout, auth)
	if err != nil {
		return nil, fmt.Errorf("actuator client: %w", err)
	}
	source := target.MetricsSource
	if source == "" {
		source = config.SpringMetricsSourceAuto
	}
	if target.UsesLegacyActuatorURLUserinfo() {
		source = config.SpringMetricsSourceActuator
	}
	if source == config.SpringMetricsSourceActuator {
		return collector.NewSpringCollector(target.Name, actuatorClient, nil, "", collector.SpringMetricsSource(source), target.CollectHostMetrics)
	}
	prometheusClient, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuth(auth))
	if err != nil {
		return nil, fmt.Errorf("prometheus client: %w", err)
	}
	prometheusURL, err := springEndpoint(target.URL, "prometheus")
	if err != nil {
		return nil, fmt.Errorf("prometheus endpoint: %w", err)
	}
	return collector.NewSpringCollector(target.Name, actuatorClient, prometheusClient, prometheusURL, collector.SpringMetricsSource(source), target.CollectHostMetrics)
}

func newStatliteMetricsCollector(target config.TargetConfig, timeout time.Duration) (monitor.Collector, error) {
	client, err := collector.NewStatliteMetricsClient(target.URL, timeout)
	if err != nil {
		return nil, fmt.Errorf("statlite metrics client: %w", err)
	}
	return collector.NewStatliteMetricsCollector(target.Name, client), nil
}

func newQuarkusCollector(target config.TargetConfig, timeout time.Duration) (monitor.Collector, error) {
	client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
	if err != nil {
		return nil, fmt.Errorf("quarkus metrics client: %w", err)
	}
	healthURL := target.HealthURL
	if healthURL == "" {
		healthURL, err = config.DefaultQuarkusHealthURL(target.URL)
		if err != nil {
			return nil, fmt.Errorf("quarkus health URL: %w", err)
		}
	}
	var healthClient *collector.QuarkusHealthClient
	if healthURL != "" {
		healthClient, err = collector.NewQuarkusHealthClient(healthURL, timeout, collectorAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("quarkus health client: %w", err)
		}
		if target.HealthURL == "" {
			healthClient.TreatNotFoundAsOptional()
		}
	}
	return collector.NewQuarkusCollector(target.Name, target.URL, client, healthClient), nil
}

func prometheusAuthConfig(auth *config.AuthConfig) *prometheus.BasicAuth {
	if auth == nil {
		return nil
	}
	return &prometheus.BasicAuth{Username: auth.Username, Password: auth.Password}
}

func collectorAuthConfig(auth *config.AuthConfig) *collector.BasicAuth {
	if auth == nil {
		return nil
	}
	return &collector.BasicAuth{Username: auth.Username, Password: auth.Password}
}

func prometheusAuth(auth *collector.BasicAuth) *prometheus.BasicAuth {
	if auth == nil {
		return nil
	}
	return &prometheus.BasicAuth{Username: auth.Username, Password: auth.Password}
}

func springEndpoint(base, endpoint string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u.Path = path.Join(u.Path, endpoint)
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func newMicronautCollector(target config.TargetConfig, timeout time.Duration) (monitor.Collector, error) {
	client, err := prometheus.NewClient(timeout, prometheus.DefaultLimits, prometheusAuthConfig(target.Auth))
	if err != nil {
		return nil, fmt.Errorf("micronaut metrics client: %w", err)
	}
	healthURL := target.HealthURL
	if healthURL == "" {
		healthURL, err = config.DefaultMicronautHealthURL(target.URL)
		if err != nil {
			return nil, fmt.Errorf("micronaut health URL: %w", err)
		}
	}
	var healthClient *collector.MicronautHealthClient
	if healthURL != "" {
		healthClient, err = collector.NewMicronautHealthClient(healthURL, timeout, collectorAuthConfig(target.Auth))
		if err != nil {
			return nil, fmt.Errorf("micronaut health client: %w", err)
		}
		if target.HealthURL == "" {
			healthClient.TreatNotFoundAsOptional()
		}
	}
	return collector.NewMicronautCollector(target.Name, target.URL, client, healthClient), nil
}
