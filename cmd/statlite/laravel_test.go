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

func TestLaravelInspect(t *testing.T) {
	const populated = `app_http_requests_total{route="item/{id}",method="GET",status="200"} 2
app_http_request_duration_seconds_count{route="item/{id}",method="GET",status="200"} 2
app_http_request_duration_seconds_sum{route="item/{id}",method="GET",status="200"} 0.1
`
	for _, tc := range []struct {
		name, namespace, body, want string
		explicit                    bool
		exit                        int
	}{
		{"populated", "app", populated, "Compatibility: compatible", true, 0},
		{"cold", "app", "\n", "Send a request", true, 0},
		{"duration without requests", "app", strings.SplitN(populated, "\n", 2)[1], "incompatible", true, 1},
		{"histogram metadata only", "app", "# TYPE app_http_request_duration_seconds histogram\n", "incompatible", true, 1},
		{"invalid request tuple", "app", strings.ReplaceAll(populated, `status="200"`, `status="2xx"`), "incompatible", true, 1},
		{"scrape route only", "app", strings.ReplaceAll(populated, "item/{id}", "/"), "Only the metrics route has been observed", true, 0},
		{"wrong namespace", "other", populated, "incompatible", true, 1},
		{"invalid namespace", "a-b", populated, "requires --prometheus-namespace", true, 2},
		{"no namespace", "", populated, "requires --prometheus-namespace", true, 2},
		{"auto declines similar families", "", populated, "no supported integration was recognized", false, 1},
		{"auto declines cold scrape", "", "\n", "no supported integration was recognized", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			args := []string{"inspect", server.URL}
			if tc.explicit {
				args = append(args, "--type", "laravel", "--prometheus-namespace", tc.namespace)
			}
			var out, errOut bytes.Buffer
			if code := run(args, &out, &errOut); code != tc.exit || !strings.Contains(out.String()+errOut.String(), tc.want) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &errOut)
			}
			path := filepath.Join(t.TempDir(), "statlite.yaml")
			if tc.exit == 0 {
				if code := run(append(args, "--create-config", path), &out, &errOut); code != 0 {
					t.Fatalf("create-config exit=%d stderr=%q", code, &errOut)
				}
				cfg, err := config.Load(path)
				if err != nil || len(cfg.Targets) != 1 || cfg.Targets[0].PrometheusNamespace != tc.namespace {
					t.Fatalf("config=%+v, error=%v", cfg, err)
				}
			} else if tc.explicit {
				if code := run(append(args, "--create-config", path), &out, &errOut); code != tc.exit {
					t.Fatalf("create-config exit=%d stderr=%q", code, &errOut)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("rejected inspection left a config file: %v", err)
				}
			}
		})
	}
}

func TestLaravelInspectAddNamespaceSelection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for _, ns := range []string{"first", "second"} {
			fmt.Fprintf(w, "%s_http_requests_total{route=\"ok\",method=\"GET\",status=\"200\"} 1\n", ns)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "statlite.yaml")
	inspect := func(namespace, name, flag string, want int) string {
		t.Helper()
		var out, stderr bytes.Buffer
		args := []string{"inspect", "--type", "laravel", "--prometheus-namespace", namespace, "--name", name, flag, path, server.URL + "/metrics"}
		if code := run(args, &out, &stderr); code != want {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, &out, &stderr)
		}
		return stderr.String()
	}
	inspect("first", "one", "--create-config", 0)
	inspect("second", "two", "--add-to-config", 0)
	if msg := inspect("first", "three", "--add-to-config", 1); !strings.Contains(msg, "already configured") {
		t.Fatalf("duplicate namespace error = %q", msg)
	}
	if msg := inspect("second", "one", "--add-to-config", 1); !strings.Contains(msg, "target name") {
		t.Fatalf("duplicate name error = %q", msg)
	}
	cfg, err := config.Load(path)
	if err != nil || len(cfg.Targets) != 2 || cfg.Targets[0].PrometheusNamespace != "first" ||
		cfg.Targets[1].PrometheusNamespace != "second" {
		t.Fatalf("config=%+v, error=%v", cfg, err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	duplicate := strings.Replace(string(content), "prometheus_namespace: second", "prometheus_namespace: first", 1)
	if duplicate == string(content) {
		t.Fatal("appended namespace is missing from YAML")
	}
	if err := os.WriteFile(path, []byte(duplicate), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(path); err == nil || !strings.Contains(err.Error(), "duplicates Laravel endpoint and namespace") {
		t.Fatalf("expected validation error for duplicated selection, got %v", err)
	}
}
