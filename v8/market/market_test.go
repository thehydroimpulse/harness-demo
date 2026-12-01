package market_test

import (
	"flag"
	"os"
	"testing"

	gludhttp "github.com/thehydroimpulse/harness-demo/glud/http"
	"github.com/thehydroimpulse/harness-demo/v8/market"
)

var update = flag.Bool("update", false, "write market.ts and index.txt from glud's tools")

// The checked-in bindings must match glud's tools, so a tool added or
// changed in glud fails here until the bindings are generated again.
func TestBindingsMatchGlud(t *testing.T) {
	var tools []market.Tool
	for _, g := range gludhttp.Catalog() {
		h := g.Handler()
		tools = append(tools, market.Tool{Name: g.Name(), Path: market.Path(g.Name()), Description: g.Description(), Input: h.Input(), Output: h.Output()})
	}
	b, err := market.NewBindings(tools)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct{ name, got, kept string }{
		{"market.ts", b.Module(), market.Module},
		{"index.txt", b.Index(), market.Index},
	} {
		if *update {
			if err := os.WriteFile(f.name, []byte(f.got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if f.got != f.kept {
			t.Errorf("%s is out of date with glud's tools: run go test ./market -update in harness/v8", f.name)
		}
	}
}
