package collector

import (
	"slices"
	"testing"
	"time"
)

func TestPrometheusProcessCapabilities(t *testing.T) {
	at := time.Unix(100, 0)
	for _, tc := range []struct {
		name  string
		start prometheusUnlabelledValue
		cpu   bool
		want  []string
	}{
		{"missing start", prometheusUnlabelledValue{}, true, []string{"metrics"}},
		{"future start", prometheusUnlabelledValue{valid: true, value: 101}, true, []string{"metrics"}},
		{"start alone", prometheusUnlabelledValue{valid: true, value: 99}, false, []string{"metrics", "process_start_time"}},
		{"rounded start and zero CPU", prometheusUnlabelledValue{valid: true, value: 100.5}, true, []string{"metrics", "process_start_time", "process_cpu_usage"}},
	} {
		p := prometheusProcess{start: tc.start, startTimeSlack: 500 * time.Millisecond}
		p.cpu.valid = tc.cpu
		if got := p.appendCapabilities([]string{"metrics"}, at); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
