package host

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// Goals runs the goals' wakes: every MembersInterval it keeps the members'
// market goals with Members and copies glud's notices that wake them with
// GludNotices, and every Interval it ticks Runner, then sends the notices the
// runs kept. A failed read of glud leaves things as they are until the next.
type Goals struct {
	Runner          harness.Runner
	Members         Members
	GludNotices     GludNotices
	Notices         Notices
	Interval        time.Duration
	MembersInterval time.Duration
}

// Run ticks until ctx ends.
func (g Goals) Run(ctx context.Context) error {
	tick := time.NewTicker(g.Interval)
	defer tick.Stop()
	var synced time.Time
	for {
		now := time.Now().UTC()
		if now.Sub(synced) >= g.MembersInterval {
			if err := g.Members.Sync(ctx, now); err != nil && ctx.Err() == nil {
				slog.Warn("keep members' goals", "error", err)
			}
			if err := g.GludNotices.Copy(ctx, now); err != nil && ctx.Err() == nil {
				slog.Warn("copy glud's notices", "error", err)
			}
			synced = now
		}
		if err := g.Runner.Tick(ctx, now); err != nil && ctx.Err() == nil {
			slog.Error("tick goals", "error", err)
		}
		if err := g.Notices.Send(ctx, now); err != nil && ctx.Err() == nil {
			slog.Warn("send notices", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Log passes each event on to Stream, and logs each goal run that ends: its
// result, cut short, or why it faulted. A wake's own run also logs what its
// model calls took from Journal: how many, their cost, and the share of input
// read from the cache. The container's logs then show every wake.
type Log struct {
	Stream  harness.Stream
	Journal harness.Journal
}

func (l Log) Send(e harness.Event) {
	l.Stream.Send(e)
	if !strings.HasPrefix(string(e.Scope), "goal/") {
		return
	}
	switch c := e.Change.(type) {
	case harness.Done:
		result := string(c.Result)
		if len(result) > 2000 {
			result = result[:2000] + "…"
		}
		l.logEnd(slog.LevelInfo, "goal run done", e.Scope, "result", result)
	case harness.Faulted:
		l.logEnd(slog.LevelError, "goal run faulted", e.Scope, "reason", c.Reason)
	}
}

// logEnd logs the end of scope, with its spend when it is a wake's own run.
// It reads the journal apart from the run, since Send must not block.
func (l Log) logEnd(level slog.Level, msg string, scope harness.ScopeID, key, value string) {
	if l.Journal == nil {
		slog.Log(context.Background(), level, msg, "scope", scope, key, value)
		return
	}
	go func() {
		ctx := context.Background()
		attrs := []any{"scope", scope, key, value}
		s, err := l.Journal.Scope(ctx, scope)
		if err == nil && s.Parent == "" {
			if spend, err := harness.TreeSpend(ctx, l.Journal, scope); err == nil {
				attrs = append(attrs, "dialogs", spend.Dialogs, "dollars", float64(spend.Cost)/1e6, "cached", spend.Usage.CacheShare())
			}
		}
		slog.Log(ctx, level, msg, attrs...)
	}()
}

// Authorization sends Value as the Authorization header of each request,
// over Base.
type Authorization struct {
	Value string
	Base  http.RoundTripper
}

func (a Authorization) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", a.Value)
	return a.Base.RoundTrip(r)
}
