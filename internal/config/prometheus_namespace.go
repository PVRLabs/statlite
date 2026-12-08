package config

import "regexp"

var prometheusNamespacePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func ValidPrometheusNamespace(namespace string) bool {
	return prometheusNamespacePattern.MatchString(namespace)
}
