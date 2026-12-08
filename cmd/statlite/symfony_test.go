package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pvrlabs/statlite/internal/config"
)

func TestSymfonyInspect(t *testing.T) {
	const cold = "# TYPE php_info gauge\nphp_info{version=\"8.4.28\"} 1\n"
	const warm = cold + `app_request_durations_histogram_seconds_count{action="all"} 1
app_request_durations_histogram_seconds_sum{action="all"} 0.1
app_http_2xx_responses_total{action="all"} 1
`
	for _, tc := range []struct {
		name, payload, namespace, want string
		typed                          bool
		exit                           int
	}{
		{"typed cold", cold, "app", "Verify APCu", true, 0},
		{"histogram metadata only", "# TYPE app_request_durations_histogram_seconds histogram\n", "app", "incompatible", true, 1},
		{"typed warm", warm, "app", "✓ latency", true, 0},
		{"wrong namespace", warm, "other", "incompatible", true, 1},
		{"invalid namespace", warm, "a-b", "requires --prometheus-namespace", true, 2},
		{"auto cold", cold, "", "no supported integration was recognized", false, 1},
		{"auto warm", warm, "", "no supported integration was recognized", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.payload)
			}))
			defer server.Close()
			args := []string{"inspect", server.URL + "/metrics"}
			if tc.typed {
				args = append(args, "--type", "symfony", "--prometheus-namespace", tc.namespace)
			}
			var out, stderr bytes.Buffer
			if code := run(args, &out, &stderr); code != tc.exit || !strings.Contains(out.String()+stderr.String(), tc.want) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &stderr)
			}
			path := filepath.Join(t.TempDir(), "statlite.yaml")
			if tc.exit != 0 {
				if tc.typed {
					if code := run(append(args, "--create-config", path), &out, &stderr); code != tc.exit {
						t.Fatalf("create-config exit=%d stderr=%q", code, &stderr)
					}
					if _, err := os.Stat(path); !os.IsNotExist(err) {
						t.Fatalf("rejected inspection left a config file: %v", err)
					}
				}
				return
			}
			if strings.Contains(out.String(), "http_404") {
				t.Fatalf("unexpected exact 404 capability: %s", &out)
			}
			if code := run(append(args, "--create-config", path), &out, &stderr); code != 0 {
				t.Fatalf("create-config exit=%d stderr=%q", code, &stderr)
			}
			cfg, err := config.Load(path)
			if err != nil || len(cfg.Targets) != 1 || cfg.Targets[0].Type != config.TargetTypeSymfony ||
				cfg.Targets[0].PrometheusNamespace != tc.namespace {
				t.Fatalf("config=%+v, error=%v", cfg, err)
			}
			if code := run(append(args, "--add-to-config", path, "--name", "another"), &out, &stderr); code != 1 ||
				!strings.Contains(stderr.String(), "already configured") {
				t.Fatalf("duplicate selection exit=%d stderr=%q", code, &stderr)
			}
		})
	}
}
