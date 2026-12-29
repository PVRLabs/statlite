package dashboard

import (
	"strings"
	"testing"
)

func TestDashboardBootstrapOrder(t *testing.T) {
	// The inline bootstrap needs both navigation and target names before it
	// can redirect a saved overview without loading the chart scripts.
	bootstrap := strings.Index(Page, "viewNavigation.resolve(")
	for _, prerequisite := range []string{navigation, `id="target-select"`} {
		if pos := strings.Index(Page, prerequisite); pos < 0 || pos >= bootstrap {
			t.Fatal("dashboard bootstrap requires navigation and the target selector first")
		}
	}
	redirect := strings.Index(Page, `location.replace("/overview")`)
	if redirect <= bootstrap || strings.Index(Page, ChartJSPath) <= redirect {
		t.Fatal("expected overview redirect before loading Chart.js")
	}
}

func TestChartScriptOrderAndCacheKey(t *testing.T) {
	vendor := strings.Index(Page, ChartJSPath)
	startup := strings.Index(Page, "{{dashboard_script_url}}")
	if vendor < 0 || startup <= vendor || !strings.HasPrefix(Script, charts) || !strings.HasSuffix(Script, dashboard) {
		t.Fatal("expected Chart.js, chart factory, then dashboard startup")
	}
	for _, changed := range []string{charts + " " + "\n" + dashboard, charts + "\n" + dashboard + " "} {
		if ScriptPath() == contentPath("/static/dashboard", []byte(changed), ".js") {
			t.Fatal("changed source retained script URL")
		}
	}
}
