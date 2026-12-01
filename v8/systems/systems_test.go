package systems

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
)

// daily is n sessions of closes for each fund, one a day from Jan 2 2025.
func daily(n int, close func(t glud.Ticker, i int) float64, tickers ...glud.Ticker) map[glud.Ticker][]glud.Bar {
	out := map[glud.Ticker][]glud.Bar{}
	start := time.Date(2025, 1, 2, 0, 0, 0, 0, glud.NewYork)
	for _, t := range tickers {
		for i := range n {
			out[t] = append(out[t], glud.Bar{StartAt: start.AddDate(0, 0, i), Close: glud.Price{Dec: glud.MustDec(fmt.Sprintf("%.4f", close(t, i)))}})
		}
	}
	return out
}

func trend(t *testing.T) System {
	t.Helper()
	source, err := os.ReadFile("testdata/trend.ts")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Compile("trend", string(source))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// wave is a price that crosses its 200 day average now and then.
func wave(t glud.Ticker, i int) float64 {
	if t == "BIL" {
		return 100
	}
	return 100 + 20*math.Sin(float64(i)/40) + float64(i)/50
}

// TestTrendMatchesGo checks the example system against its Go twin on
// every session after the warm-up.
func TestTrendMatchesGo(t *testing.T) {
	bars := daily(600, wave, "QQQ", "TQQQ", "BIL")
	targets, err := targetsOf(trend(t), t.Context(), bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 600-199 {
		t.Fatalf("targets = %d, want %d", len(targets), 600-199)
	}
	index := map[time.Time]int{}
	for i, b := range bars["QQQ"] {
		index[b.StartAt] = i
	}
	held := map[string]int{}
	for _, target := range targets {
		i := index[target.Session]
		var sum float64
		for _, b := range bars["QQQ"][i-199 : i+1] {
			sum += b.Close.Float64()
		}
		close, sma := bars["QQQ"][i].Close.Float64(), sum/200
		want := "BIL"
		if close > sma*1.03 {
			want = "TQQQ"
		} else if close > sma {
			want = "QQQ"
		}
		if len(target.Weights) != 1 || !target.Weights[glud.Ticker(want)].Equal(glud.DecOf(1)) {
			t.Fatalf("on %s: %v, want %s", target.Session, target.Weights, want)
		}
		held[want]++
	}
	if len(held) != 3 {
		t.Errorf("the wave held only %v", held)
	}
}

// TestSystemMatchesSymphony runs a system and a symphony with the same rule
// through the same backtest, which gives both the same fills.
func TestSystemMatchesSymphony(t *testing.T) {
	bars := daily(600, wave, "QQQ", "BIL")
	system, err := Compile("above", `import type { Step } from "@harness/engine";
export const universe = ["QQQ", "BIL"];
export default (at: Step) => (at.close("QQQ") > at.sma("QQQ", 200) ? { QQQ: 1 } : { BIL: 1 });`)
	if err != nil {
		t.Fatal(err)
	}
	fromSystem, err := targetsOf(system, t.Context(), bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	symphony := glud.Symphony{Name: "above", Root: glud.Block{Kind: glud.If,
		Condition: glud.Condition{Left: glud.Operand{Indicator: glud.Indicator{Fn: glud.CurrentPrice}, Ticker: "QQQ"},
			Right: glud.Operand{Indicator: glud.Indicator{Fn: glud.AveragePrice, Window: 200}, Ticker: "QQQ"}, IsGreater: true},
		Children: []glud.Block{{Kind: glud.Hold, Ticker: "QQQ"}, {Kind: glud.Hold, Ticker: "BIL"}}}}
	fromSymphony := symphony.Targets(bars, nil)
	test := glud.Backtest{Cash: glud.DecOf(10_000), Cost: glud.MustDec("0.0005")}
	a, err := test.Run(fromSystem, bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := test.Run(fromSymphony, bars, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest != b.Digest || a.Scores.Trades < 3 {
		t.Errorf("system %+v, symphony %+v", a.Scores, b.Scores)
	}
}

func TestSystemRefuses(t *testing.T) {
	bars := daily(10, wave, "QQQ", "BIL")
	for _, tt := range []struct {
		name, source, want string
	}{
		{"no universe", `export default () => ({ QQQ: 1 });`, "must export its universe"},
		{"a fund outside the universe", `export const universe = ["QQQ"];
export default (at) => { at.close("QQQ"); if (at.session > "2025-01-05") at.close("BIL"); return { QQQ: 1 }; };`, "BIL is not in the system's universe"},
		{"the clock", `export const universe = ["QQQ"];
export default () => ({ QQQ: Date.now() > 0 ? 1 : 0 });`, ""},
		{"weights that aren't numbers", `export const universe = ["QQQ"];
export default (at) => (at.session > "2025-01-05" ? { QQQ: "all" } : { QQQ: 1 });`, "weights must be an object of numbers"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Compile(tt.name, tt.source)
			if err != nil {
				t.Fatal(err)
			}
			targets, err := targetsOf(s, t.Context(), bars, nil)
			if tt.want == "" {
				// Every session fails, so there is no target and no error.
				if err != nil || len(targets) != 0 {
					t.Fatalf("targets = %v, err = %v", targets, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestSystemStops checks that a system stops when its time runs out or its
// memory passes maxHeap, with an error in place of targets.
func TestSystemStops(t *testing.T) {
	bars := daily(10, wave, "QQQ")
	for _, tt := range []struct {
		name, body string
		timeout    time.Duration
	}{
		{"time", `for (;;) {}`, 200 * time.Millisecond},
		{"memory", `const a = []; for (;;) a.push("x".repeat(1000) + a.length);`, 10 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Compile(tt.name, `export const universe = ["QQQ"];
export default () => { `+tt.body+` };`)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), tt.timeout)
			defer cancel()
			if _, err := targetsOf(s, ctx, bars, nil); err == nil {
				t.Fatal("ran on")
			}
		})
	}
}

// targetsOf collects a system's targets, stopping at the first error.
func targetsOf(s System, ctx context.Context, daily, tradePrices map[glud.Ticker][]glud.Bar) ([]glud.Target, error) {
	var out []glud.Target
	for t, err := range s.Targets(ctx, daily, tradePrices) {
		if err != nil {
			return out, err
		}
		out = append(out, t)
	}
	return out, nil
}

// TestSystemErrorsPointAtTheSource checks that an error names the session it
// stopped at and the line in the system's TypeScript it came from.
func TestSystemErrorsPointAtTheSource(t *testing.T) {
	bars := daily(10, wave, "QQQ", "BIL")
	for _, tt := range []struct {
		name, source, want string
		line               int
		hasSession         bool
	}{
		{"weights past 1", `import type { Step } from "@harness/engine";
export const universe = ["QQQ", "BIL"];
export default function decide(at: Step) {
  return at.session > "2025-01-05" ? { QQQ: 0.9, BIL: 0.5 } : { QQQ: 1 };
}`, "weights sum to 1.4, more than 1", 3, true},
		{"a throw", `export const universe = ["QQQ"];
function check(n: number) {
  if (n > 2) throw new Error("too far");
}
export default function decide(at) {
  check(at.session > "2025-01-05" ? 3 : 1);
  return { QQQ: 1 };
}`, "too far", 3, true},
		{"a read outside the universe", `export const universe = ["QQQ"];
export default function decide(at) {
  const q = at.close("QQQ");
  if (at.session > "2025-01-05") return { QQQ: at.close("BIL") > q ? 1 : 0 };
  return { QQQ: 1 };
}`, "BIL is not in the system's universe", 4, true},
		{"a syntax error", `export const universe = ["QQQ"];
export default function decide(at) {
  return { QQQ: 1 ;
}`, "Expected", 3, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Compile("system", tt.source)
			if err == nil {
				_, err = targetsOf(s, t.Context(), bars, nil)
			}
			var se *glud.SystemError
			if !errors.As(err, &se) || !strings.Contains(se.Message, tt.want) || se.Line != tt.line || se.Session.IsZero() == tt.hasSession {
				t.Fatalf("err = %#v, want %q at line %d", err, tt.want, tt.line)
			}
		})
	}
}
