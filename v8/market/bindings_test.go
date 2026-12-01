package market_test

import (
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/thehydroimpulse/harness-demo/v8/market"
)

type reading struct {
	Ticker string             `json:"ticker" jsonschema:"the fund"`
	Close  *float64           `json:"close"`
	Moves  []float64          `json:"moves"`
	Holds  map[string]float64 `json:"holds"`
	Note   string             `json:"note,omitempty"`
}

type query struct {
	Ticker string `json:"ticker"`
	Days   int    `json:"days,omitempty"`
}

func schema[T any](t *testing.T) *jsonschema.Schema {
	t.Helper()
	s, err := jsonschema.For[T](nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBindings(t *testing.T) {
	b, err := market.NewBindings([]market.Tool{
		{Name: "read_fund", Path: "funds.read", Description: "One fund.", Input: schema[query](t), Output: schema[reading](t)},
		{Name: "day", Path: "day", Description: "The day.", Input: schema[struct{}](t), Output: schema[[]reading](t)},
	})
	if err != nil {
		t.Fatal(err)
	}
	module := b.Module()
	for _, want := range []string{
		"  day(): DayOutput;\n",
		"  funds: {\n    /** One fund. */\n    read(input: FundsReadInput): FundsReadOutput;\n  };\n",
		"  day: () => program.tool(\"day\"),\n",
		"    read: (input) => program.tool(\"read_fund\", input),\n",
		"export interface FundsReadInput {\n  ticker: string;\n  days?: number;\n}\n",
		"  /** the fund */\n  ticker: string;\n  close: number | null;\n  moves: number[] | null;\n  holds: Record<string, number>;\n  note?: string;\n",
		"export type DayOutput = {\n",
	} {
		if !strings.Contains(module, want) {
			t.Errorf("Module lacks %q:\n%s", want, module)
		}
	}
	if want := "  \"funds.read\": `/** One fund. */\nmarket.funds.read(input: FundsReadInput): FundsReadOutput;\n\ninterface FundsReadInput {"; !strings.Contains(module, want) {
		t.Errorf("Module lacks %q:\n%s", want, module)
	}
	index := b.Index()
	if !strings.Contains(index, "- market.day: The day\n- market.funds.read: One fund\n") || strings.Contains(index, "interface") {
		t.Errorf("Index:\n%s", index)
	}
}

func TestBindingsRefuseSharedPaths(t *testing.T) {
	for _, paths := range [][2]string{{"risk", "risk"}, {"risk", "risk.measure"}, {"risk", "Risk"}, {"risk", "search"}} {
		_, err := market.NewBindings([]market.Tool{{Name: "a", Path: paths[0]}, {Name: "b", Path: paths[1]}})
		if err == nil {
			t.Errorf("NewBindings took the paths %q", paths)
		}
	}
}
