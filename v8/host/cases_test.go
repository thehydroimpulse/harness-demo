package host_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

// cellModel replies to every prompt with one cell that runs code, which
// submits the result.
func cellModel(code string) harness.Model {
	return local.Model(func(_ context.Context, p harness.Prompt, _ func(harness.Delta)) (harness.Reply, error) {
		input, err := json.Marshal(map[string]string{"code": code})
		if err != nil {
			return harness.Reply{}, err
		}
		reply := harness.Reply{Stop: harness.StopEnd, Cost: 1000, Calls: []harness.Call{{ID: fmt.Sprintf("call_%d", len(p.Messages)), Name: "run", Input: input}}}
		turn, err := json.Marshal(reply)
		if err != nil {
			return harness.Reply{}, err
		}
		reply.Message = harness.Message{Role: "assistant", Turn: turn}
		return reply, nil
	})
}

// judgedModel is cellModel(code), except that it calls decide with pick
// when a prompt offers decide, as the judge's does.
func judgedModel(code, pick string) harness.Model {
	cells := cellModel(code)
	return local.Model(func(ctx context.Context, p harness.Prompt, delta func(harness.Delta)) (harness.Reply, error) {
		if len(p.Functions) == 0 || p.Functions[0].Name != "decide" {
			return cells.Reply(ctx, p, delta)
		}
		reply := harness.Reply{Stop: harness.StopEnd, Cost: 100, Calls: []harness.Call{{ID: "call_decide", Name: "decide", Input: json.RawMessage(`{"pick":"` + pick + `","why":"it says no decision twice"}`)}}}
		turn, err := json.Marshal(reply)
		if err != nil {
			return harness.Reply{}, err
		}
		reply.Message = harness.Message{Role: "assistant", Turn: turn}
		return reply, nil
	})
}

// wakeCode reads the day, keeps a take and submits a result, as a market wake does.
const wakeCode = `const day = await market.day();
await host.commit({ writes: [{ id: "day/u1/2026-11-30", kind: "day", body: { headline: "SPY sits on its 200 day line", note: null, order: [day.items[0].key], decision: null } }] });
submit(ANSWER);`

// TestCases checks that the owner of a market goal's run keeps it as a case
// of their own, which holds what its tools returned, and that the market
// suite runs it again on those results and grades it, for them alone.
func TestCases(t *testing.T) {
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
	day := 0
	tools := local.Tools{"day": func(context.Context, json.RawMessage) (harness.ToolResult, error) {
		day++
		return harness.ToolResult{Output: json.RawMessage(`{"items":[{"key":"near/spy","text":"SPY 0.1% above its line"}]}`)}, nil
	}}
	good := strings.ReplaceAll(wakeCode, "ANSWER", `"- **SPY**: 0.1% above its 200 day line.\n\nNo decision. No notice."`)
	r := harness.Runner{Journal: j, Engine: v8.Engine{Programs: sources}, Model: cellModel(good), Tools: tools}
	for range 20 {
		if err := r.Tick(ctx, now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := j.Runs(ctx, "goal/market/u1", now.Add(-time.Hour))
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %+v, %v", runs, err)
	}
	if _, ok := runs[0].State.(harness.Done); !ok {
		t.Fatalf("the wake ended %+v", runs[0].State)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /cases/{id...}", host.Cases{Journal: j, Now: func() time.Time { return now }})
	keepScope := func(id harness.ScopeID, user string) int {
		req := httptest.NewRequest(http.MethodPost, "/cases/"+string(id), nil)
		req.Header.Set(host.PersonHeader, user)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w.Code
	}
	keep := func(user string) int { return keepScope(runs[0].ID, user) }
	tree, err := j.Tree(ctx, runs[0].ID)
	if err != nil || len(tree) < 2 {
		t.Fatalf("tree %+v, %v", tree, err)
	}
	if code := keepScope(tree[1].ID, "u1"); code != http.StatusConflict {
		t.Errorf("keeping a step inside the run got %d", code)
	}
	if code := keep("u2"); code != http.StatusForbidden {
		t.Errorf("another person keeping it got %d", code)
	}
	if code := keep("u1"); code != http.StatusOK {
		t.Fatalf("the owner keeping it got %d", code)
	}
	kept, err := j.Records(ctx, harness.Query{Kind: host.CaseKind})
	if err != nil || len(kept) != 1 || kept[0].Owner != "u1" || !strings.HasPrefix(string(kept[0].ID), "case/market/u1/now/") ||
		!strings.Contains(string(kept[0].Body), "SPY 0.1% above its line") || !strings.Contains(string(kept[0].Body), `"headline":"SPY sits on its 200 day line"`) {
		t.Fatalf("cases %+v, %v", kept, err)
	}

	// Before any live run the market suite's kept report is empty, not missing.
	nothing := &host.Evals{Suites: []string{suites.MarketName}, Reports: j}
	if kept, ok, err := nothing.Entry(ctx, suites.MarketName, string(host.KeptMode), "u1"); err != nil || !ok || len(kept.Results) != 0 {
		t.Fatalf("kept %+v, %v, %v", kept, ok, err)
	}

	for _, tc := range []struct {
		name    string
		answer  string
		pick    string
		rereads bool
		passed  bool
	}{
		{"in shape", `"- **[SPY](fund:SPY)**: 0.1% above its 200 day line.\n\nNo decision. No notice."`, "follows", false, true},
		{"prose", `"I ran a fresh read and saved it. There was no decision because nothing calls for one."`, "follows", false, false},
		{"slop", `"- **[SPY](fund:SPY)**: 0.1% above its 200 day line.\n\nNo decision, since nothing calls for one. No notice."`, "breaks", false, false},
		{"rereads", `"- **[SPY](fund:SPY)**: 0.1% above its 200 day line.\n\nNo decision. No notice."`, "follows", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code := strings.ReplaceAll(wakeCode, "ANSWER", tc.answer)
			if tc.rereads {
				code = "await market.day();\n" + code
			}
			e := &host.Evals{Suites: []string{suites.MarketName}, Live: judgedModel(code, tc.pick), MaxCost: 1_000_000, Reports: j}
			entry, err := e.Start(ctx, suites.MarketName, host.LiveMode, "u1")
			if err != nil {
				t.Fatal(err)
			}
			for entry.IsRunning {
				time.Sleep(10 * time.Millisecond)
				if entry, _, err = e.Entry(ctx, suites.MarketName, entry.ID, "u1"); err != nil {
					t.Fatal(err)
				}
			}
			if entry.Reason != "" || len(entry.Results) != 1 || entry.Results[0].Passed != tc.passed ||
				(tc.pick == "breaks" && !strings.Contains(entry.Results[0].Reason, "it says no decision twice")) ||
				(tc.rereads && !strings.Contains(entry.Results[0].Reason, "already read (1 repeat call")) {
				t.Fatalf("entry %+v", entry)
			}
			if _, ok, _ := e.Entry(ctx, suites.MarketName, entry.ID, "u2"); ok {
				t.Error("another person sees the run")
			}
		})
	}
	if kept, ok, err := nothing.Entry(ctx, suites.MarketName, string(host.KeptMode), "u1"); err != nil || !ok || len(kept.Results) != 1 {
		t.Errorf("kept after live runs %+v, %v, %v", kept, ok, err)
	}
	if day != 1 {
		t.Errorf("the suite called the real day tool %d more times", day-1)
	}
}
