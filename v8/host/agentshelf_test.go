package host_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/host"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// TestAgentShelf checks that a draft of a person's market charter runs
// their last wake again, next to the live charter, passes only when it
// fails no wake the live charter passes, and ships as the person's goal.
func TestAgentShelf(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 3, 40, 0, 0, time.UTC)
	operator := harness.Person{ID: "operator", Journal: j}
	if err := goals.Keep(ctx, operator, now.Add(-time.Hour), goals.Member{User: "u1", Name: "Dana"}.Market()); err != nil {
		t.Fatal(err)
	}
	if _, err := (harness.Person{ID: "u1", Journal: j}).Commit(ctx, now, harness.Transition{Writes: []harness.Write{goals.Member{User: "u1"}.WakeRequest(now)}}); err != nil {
		t.Fatal(err)
	}
	sources, err := suites.Programs()
	if err != nil {
		t.Fatal(err)
	}
	tools := local.Tools{"day": func(context.Context, json.RawMessage) (harness.ToolResult, error) {
		return harness.ToolResult{Output: json.RawMessage(`{"items":[{"key":"near/spy","text":"SPY 0.1% above its line"}]}`)}, nil
	}}
	inShape := strings.ReplaceAll(wakeCode, "ANSWER", `"- **[SPY](fund:SPY)**: 0.1% above its 200 day line.\n\nNo decision. No notice."`)
	r := harness.Runner{Journal: j, Engine: v8.Engine{Programs: sources}, Model: cellModel(inShape), Tools: tools}
	for range 20 {
		if err := r.Tick(ctx, now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	// The model writes prose on a charter that holds "Answer in prose.", and
	// in the charter's shape otherwise.
	prose := strings.ReplaceAll(wakeCode, "ANSWER", `"I ran a fresh read and saved it. There was no decision because nothing calls for one."`)
	model := local.Model(func(ctx context.Context, p harness.Prompt, delta func(harness.Delta)) (harness.Reply, error) {
		prompt, _ := json.Marshal(p)
		if strings.Contains(string(prompt), "Answer in prose.") {
			return judgedModel(prose, "follows").Reply(ctx, p, delta)
		}
		return judgedModel(inShape, "follows").Reply(ctx, p, delta)
	})
	shelf := host.AgentShelf{Journal: j, Model: model, MaxCost: 1_000_000, Now: func() time.Time { return now.Add(time.Hour) }}
	live, err := shelf.Live(ctx, "u1", "market")
	if err != nil || !strings.Contains(live.Text, "Dana") {
		t.Fatalf("live %+v, %v", live, err)
	}
	if _, err := shelf.Live(ctx, "u1", "other"); err == nil {
		t.Error("an agent that is not there")
	}

	check, err := shelf.Check(ctx, "u1", "market", live.Text+"\n\nKeep it short.")
	if err != nil || !check.IsPassing() || len(check.Replays) != 1 || !check.Replays[0].Draft.IsPassing || !strings.Contains(check.Replays[0].Draft.Result, "SPY") || !strings.HasSuffix(check.Replays[0].Label, " now") {
		t.Fatalf("a draft as good as live: %+v, %v", check, err)
	}
	check, err = shelf.Check(ctx, "u1", "market", live.Text+"\n\nAnswer in prose.")
	if err != nil || check.IsPassing() || !check.Replays[0].Live.IsPassing || check.Replays[0].Draft.IsPassing {
		t.Fatalf("a draft worse than live: %+v, %v", check, err)
	}

	if _, err := shelf.Ship(ctx, "u1", "market", live.Text+"\n\nKeep it short.", now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	shipped, err := shelf.Live(ctx, "u1", "market")
	if err != nil || !strings.HasSuffix(shipped.Text, "Keep it short.") || shipped.Version == live.Version {
		t.Fatalf("after ship: %+v, %v", shipped, err)
	}
	// The goal is the person's now, so keeping the member's goals leaves it.
	if err := goals.Keep(ctx, operator, now.Add(3*time.Hour), goals.Member{User: "u1", Name: "Dana"}.Market()); err != nil {
		t.Fatal(err)
	}
	if kept, _ := shelf.Live(ctx, "u1", "market"); kept.Text != shipped.Text {
		t.Error("keeping the member's goals undid the shipped charter")
	}
}
