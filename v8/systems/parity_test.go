package systems

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/glud/composer"
)

// walks is n sessions of seeded random closes for each fund, each with a
// volatility of its own, and a 3:45 price near each close.
func walks(n int, tickers []glud.Ticker, seed uint64) (daily, tradePrices map[glud.Ticker][]glud.Bar) {
	r := rand.New(rand.NewPCG(seed, seed))
	daily, tradePrices = map[glud.Ticker][]glud.Bar{}, map[glud.Ticker][]glud.Bar{}
	start := time.Date(2022, 1, 3, 0, 0, 0, 0, glud.NewYork)
	price := func(x float64) glud.Price { return glud.Price{Dec: glud.MustDec(fmt.Sprintf("%.4f", x))} }
	for _, t := range tickers {
		vol := 0.005 + 0.04*r.Float64()
		x := 50 + 100*r.Float64()
		for i := range n {
			x *= math.Exp(vol*r.NormFloat64() + 0.0003)
			at := start.AddDate(0, 0, i)
			daily[t] = append(daily[t], glud.Bar{StartAt: at, Close: price(x)})
			tradePrices[t] = append(tradePrices[t], glud.Bar{StartAt: at, Close: price(x * (1 + vol/4*r.NormFloat64()))})
		}
	}
	return daily, tradePrices
}

// TestPortsMatchSymphonies runs each ported symphony and the symphony it
// came from on the same closes and 3:45 prices, and checks they hold the
// same funds at every session. A port can start a session or two sooner on
// real closes, since a symphony also reads the branches it doesn't take,
// which need their own history.
func TestPortsMatchSymphonies(t *testing.T) {
	for _, tt := range []struct{ port, symphony string }{
		{"kmlm.ts", "kmlm.json"},
		{"public-jason.ts", "public-stuff.json"},
	} {
		t.Run(tt.port, func(t *testing.T) {
			raw, err := os.ReadFile("../../../glud/cmd/glud/symphonies/" + tt.symphony)
			if err != nil {
				t.Fatal(err)
			}
			symphony, err := composer.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			source, err := os.ReadFile(tt.port)
			if err != nil {
				t.Fatal(err)
			}
			port, err := Compile(tt.port, string(source))
			if err != nil {
				t.Fatal(err)
			}
			settings, err := port.Settings(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(settings.Universe, symphony.Tickers()) || !settings.Corridor.Equal(symphony.Corridor) {
				t.Fatalf("settings = %v, want %v and corridor %s", settings, symphony.Tickers(), symphony.Corridor)
			}
			daily, tradePrices := walks(700, symphony.Tickers(), 7)
			got, err := targetsOf(port, t.Context(), daily, tradePrices)
			if err != nil {
				t.Fatal(err)
			}
			want := symphony.Targets(daily, tradePrices)
			for len(got) > len(want) && got[0].Session.Before(want[0].Session) {
				got = got[1:]
			}
			if len(got) != len(want) || len(want) < 300 {
				t.Fatalf("%d targets, want %d", len(got), len(want))
			}
			held := map[string]bool{}
			for i, w := range want {
				g := got[i]
				if !g.Session.Equal(w.Session) || !isNear(g.Weights, w.Weights) {
					t.Fatalf("on %s: port holds %v, symphony %v", glud.NewYorkDate(w.Session), g.Weights, w.Weights)
				}
				held[w.Weights.String()] = true
			}
			t.Logf("%d sessions, %d different holdings", len(want), len(held))
		})
	}
}

// isNear reports whether a and b hold the same funds, apart from rounding
// to a basis point.
func isNear(a, b glud.Weights) bool {
	for t, w := range b {
		if math.Abs(a[t].Float64()-w.Float64()) > 0.0002 {
			return false
		}
	}
	for t := range a {
		if _, ok := b[t]; !ok {
			return false
		}
	}
	return true
}
