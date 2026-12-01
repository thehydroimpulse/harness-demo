package host_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestLog logs the goal runs that end, and passes every event on.
func TestLog(t *testing.T) {
	var out bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	hub := &harness.Hub{}
	events, stop := hub.Subscribe("goal/market/close/1", 8)
	defer stop()
	l := host.Log{Stream: hub}
	l.Send(harness.Event{Scope: "goal/market/close/1", Change: harness.Done{Result: json.RawMessage(`{"answer":"watch SOXL"}`)}})
	l.Send(harness.Event{Scope: "goal/memory/nightly/1", Change: harness.Faulted{Reason: "no grant"}})
	l.Send(harness.Event{Scope: "eval/short/dev/1", Change: harness.Done{}})
	if len(events) != 1 {
		t.Fatalf("passed on %d events of goal/market/close/1, want 1", len(events))
	}
	logged := out.String()
	for _, want := range []string{"goal run done", "watch SOXL", "goal run faulted", "no grant"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log lacks %q:\n%s", want, logged)
		}
	}
	if strings.Contains(logged, "eval/short") {
		t.Errorf("logged a run that is not a goal's:\n%s", logged)
	}
}
