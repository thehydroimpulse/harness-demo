package systems

import (
	"os"
	"testing"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/glud/composer"
)

// BenchmarkBacktest times a full history run of each port and the symphony
// it came from: about 16 years of closes, read and traded.
func BenchmarkBacktest(b *testing.B) {
	for _, tt := range []struct{ port, symphony string }{
		{"kmlm.ts", "kmlm.json"},
		{"public-jason.ts", "public-stuff.json"},
	} {
		raw, err := os.ReadFile("../../../glud/cmd/glud/symphonies/" + tt.symphony)
		if err != nil {
			b.Fatal(err)
		}
		symphony, err := composer.Parse(raw)
		if err != nil {
			b.Fatal(err)
		}
		source, err := os.ReadFile(tt.port)
		if err != nil {
			b.Fatal(err)
		}
		port, err := Compile(tt.port, string(source))
		if err != nil {
			b.Fatal(err)
		}
		daily, tradePrices := walks(4000, symphony.Tickers(), 7)
		trade := glud.Backtest{Cash: glud.DecOf(10_000), Cost: glud.MustDec("0.0005"), Lag: 1, Corridor: symphony.Corridor}
		b.Run(tt.port+"/system", func(b *testing.B) {
			for b.Loop() {
				targets, err := targetsOf(port, b.Context(), daily, tradePrices)
				if err != nil {
					b.Fatal(err)
				}
				if _, err := trade.Run(targets, daily, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(tt.port+"/symphony", func(b *testing.B) {
			for b.Loop() {
				targets := symphony.Targets(daily, tradePrices)
				if _, err := trade.Run(targets, daily, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
		targets := symphony.Targets(daily, tradePrices)
		b.Run(tt.port+"/trade", func(b *testing.B) {
			for b.Loop() {
				if _, err := trade.Run(targets, daily, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// TestFullHistoryDigests runs each port and the symphony it came from over
// about 16 years of seeded closes, and checks their fills against the
// digests the engine gave before its reads were kept and its runs streamed.
// A change that moves a digest changes what a backtest trades.
func TestFullHistoryDigests(t *testing.T) {
	for _, tt := range []struct{ port, symphony, system, replay string }{
		{"kmlm.ts", "kmlm.json", "4fc98bcefc5ec3b08126a2565d377088ba9fd38c102b8af789815cb6f8239958", "4fc98bcefc5ec3b08126a2565d377088ba9fd38c102b8af789815cb6f8239958"},
		{"public-jason.ts", "public-stuff.json", "3f14bec5876a368f6c7635739fa31ecb1d556cfe491eb4fbd07b8e22d3d4345b", "6be7ad79d8519638667bff82261b79e3009f213c18e7b6158e62f849ad3bbf31"},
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
			daily, tradePrices := walks(4000, symphony.Tickers(), 7)
			trade := glud.Backtest{Cash: glud.DecOf(10_000), Cost: glud.MustDec("0.0005"), Lag: 1, Corridor: symphony.Corridor}
			targets, err := targetsOf(port, t.Context(), daily, tradePrices)
			if err != nil {
				t.Fatal(err)
			}
			run, err := trade.Run(targets, daily, nil)
			if err != nil || run.Digest != tt.system {
				t.Errorf("system digest %s, %v, want %s", run.Digest, err, tt.system)
			}
			run, err = trade.Run(symphony.Targets(daily, tradePrices), daily, nil)
			if err != nil || run.Digest != tt.replay {
				t.Errorf("symphony digest %s, %v, want %s", run.Digest, err, tt.replay)
			}
		})
	}
}
