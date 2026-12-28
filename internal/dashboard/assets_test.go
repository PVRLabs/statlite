package dashboard

import (
	"strings"
	"testing"
)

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
