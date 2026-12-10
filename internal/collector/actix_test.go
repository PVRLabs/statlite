package collector

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pvrlabs/statlite/internal/prometheus"
)

func TestActixNamespaceAndLabels(t *testing.T) {
	actix := `actix_http_requests_total{endpoint="/item/{id}",method="CUSTOM",status="500"} 2
actix_http_requests_duration_seconds_count{endpoint="/item/{id}",method="CUSTOM",status="500"} 2
actix_http_requests_duration_seconds_sum{endpoint="/item/{id}",method="CUSTOM",status="500"} 1
`
	for _, tc := range []struct {
		name, body string
		compatible bool
	}{
		{"actix", actix, true},
		{"empty namespace", strings.ReplaceAll(actix, "actix_", ""), false},
		{"custom namespace", strings.ReplaceAll(actix, "actix_", "my_app_"), false},
		{"axum only", axumTuple("/item/{id}", "GET", "200", 9, 9), false},
		{"mixed families", actix + axumTuple("/item/{id}", "CUSTOM", "500", 9, 9), true},
		{"empty method", strings.ReplaceAll(actix, "CUSTOM", ""), false},
		{"invalid method", strings.ReplaceAll(actix, "CUSTOM", "BAD METHOD"), false},
		{"scrape route", strings.ReplaceAll(actix, "/item/{id}", "/metrics"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client, err := prometheus.NewClient(time.Second, DirectRoutePrometheusLimits(), nil)
			if err != nil {
				t.Fatal(err)
			}
			scrape, err := scrapeNativeHTTP(t.Context(), server.URL+"/metrics", client, actixProfile())
			if !tc.compatible {
				if !IsNativeHTTPIncompatible(err) {
					t.Fatalf("expected incompatible exporter, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if total, _, ok := scrape.durationTotal(); !ok || total != 1 ||
				scrape.totals.requests != 2 || scrape.totals.serverErrors != 2 {
				t.Fatalf("unexpected Actix totals: %+v, duration %v (valid %v)", scrape.totals, total, ok)
			}
		})
	}
}
