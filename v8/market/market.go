// Package market holds the typed bindings programs and cells call glud's
// tools through, generated from glud's own tool definitions
// (gludhttp.Catalog): market.ts is the @harness/market module, and index.txt
// lists its functions in a line each for the model's prompt. A cell reads a
// tool's full declaration with market.search only when it needs it. A new
// glud tool appears in both once they are generated again:
// go test ./market -update.
package market

import (
	_ "embed"
	"maps"
	"strings"
)

// Module is the TypeScript of @harness/market.
//
//go:embed market.ts
var Module string

// Index lists the functions on market, a line each, for the prompt.
//
//go:embed index.txt
var Index string

// paths groups glud's tools under market, by tool name. A tool not listed
// here sits at market.<name>.
var paths = map[string]string{
	"get_portfolio_state": "portfolio.get_state",
	"mix":                 "portfolio.mix",
	"portfolio_risk":      "portfolio.risk",
	"risk":                "risk.history",
	"measure_risk":        "risk.measure",
	"documents":           "documents.list",
	"document":            "documents.read",
	"get_goodwill":        "filings.goodwill",
	"jobs":                "jobs.list",
	"run_job":             "jobs.run",
}

// Path is where the tool name sits under market, such as
// "portfolio.get_state" for get_portfolio_state.
func Path(name string) string {
	if p, ok := paths[name]; ok {
		return p
	}
	return strings.ToLower(name)
}

// Paths returns where each tool whose path is not its own name sits under
// market, by tool name.
func Paths() map[string]string { return maps.Clone(paths) }
