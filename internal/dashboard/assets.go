package dashboard

// This file embeds the dashboard HTML and static image assets.

import (
	"crypto/sha256"
	"fmt"
	"strings"

	_ "embed"
)

//go:embed static/index.html
var page string

//go:embed static/shared.css
var sharedCSS string

//go:embed static/navigation.js
var navigation string

//go:embed static/overview.html
var overviewPage string

//go:embed static/overview.js
var OverviewScript string

var OverviewScriptPath = contentPath("/static/overview", []byte(OverviewScript), ".js")

func withNavigation(markup string) string {
	return strings.NewReplacer("{{shared_css}}", sharedCSS, "{{navigation}}", navigation).Replace(markup)
}

var Page = withNavigation(page)
var OverviewPage = withNavigation(overviewPage)

//go:embed static/attention.html
var AttentionMarkup string

//go:embed static/charts.js
var charts string

//go:embed static/dashboard.js
var dashboard string

// Script loads the chart factory before dashboard startup. Both sources
// share one cache key and one request.
var Script = charts + "\n" + dashboard

// ScriptPath is content-addressed so a binary upgrade can safely use immutable
// browser caching without leaving the dashboard paired with an old script.
func ScriptPath() string {
	return contentPath("/static/dashboard", []byte(Script), ".js")
}

//go:embed static/statlite-icon.png
var StatliteIconPNG []byte

//go:embed static/vendor/chart.4.6.1.min.js
var ChartJS []byte

//go:embed static/fonts/orbitron-2.001-700.woff2
var OrbitronFontWoff2 []byte

const (
	ChartJSPath      = "/static/vendor/chart.4.6.1.min.js"
	OrbitronFontPath = "/static/fonts/orbitron-2.001-700.woff2"
)

func contentPath(prefix string, content []byte, suffix string) string {
	sum := sha256.Sum256(content)
	return fmt.Sprintf("%s.%x%s", prefix, sum[:8], suffix)
}
