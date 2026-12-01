package v8_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
)

var (
	bg      = context.Background()
	start   = time.Date(2026, 11, 24, 14, 30, 0, 0, time.UTC)
	program = harness.Program{Name: "check", Version: "v1"}
)

// counter adds one to the counter record and returns the new value.
const counter = `
async function main(input, host) {
  const [c] = host.query({ id: "counter" });
  const n = c ? c.body + 1 : 1;
  host.commit({
    writes: [{ id: "counter", kind: "counter", body: n }],
    reads: c ? [{ id: c.id, version: c.version }] : [],
  });
  return n;
}`

func TestEngine(t *testing.T) {
	t.Run("done", func(t *testing.T) {
		j, r := setup(t, counter)
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`1`)})
		wantOps(t, j, "a", harness.QueryOp, harness.CommitOp)
	})

	t.Run("rerun after a crash writes once", func(t *testing.T) {
		j, _ := setup(t, counter)
		ctx, crash := context.WithCancel(bg)
		crashing := harness.Runner{Journal: crashAfterCommit{j, crash}, Engine: engine(counter)}
		if err := crashing.Run(ctx, "a", start); !errors.Is(err, context.Canceled) {
			t.Fatalf("crashed Run = %v", err)
		}
		wantState(t, j, "a", harness.Runnable{})
		r := harness.Runner{Journal: j, Engine: engine(counter)}
		must(t, r.Run(bg, "a", start.Add(time.Minute)))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`1`)})
		records, err := j.Records(bg, harness.Query{ID: "counter"})
		must(t, err)
		if len(records) != 1 || records[0].Version != 1 {
			t.Errorf("counter = %+v, want version 1", records)
		}
	})

	t.Run("park until a time", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  const before = host.now();
  host.subscribe({ name: "later", on: { at: new Date(before.getTime() + 3600 * 1000) }, once: true });
  const [woke] = host.park();
  return [before.toISOString(), host.now().toISOString(), woke.note];
}`)
		must(t, r.Tick(bg, start))
		wantState(t, j, "a", harness.Parked{})
		must(t, r.Tick(bg, start.Add(61*time.Minute)))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`["2026-11-24T14:30:00.000Z","2026-11-24T15:31:00.000Z","later"]`)})
		wantOps(t, j, "a", harness.ClockOp, harness.QueryOp, harness.CommitOp, harness.ParkOp, harness.ClockOp)
	})

	t.Run("a batch run resumes its agent", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  if (input.sub) {
    const odds = input.events.map((e) => e.body);
    if (odds.some((o) => o >= 0.5)) host.resume("a", { note: "odds crossed", data: odds });
    return odds;
  }
  host.subscribe({ name: "odds", on: { kind: "odds" }, run: { name: "check", version: "v1" }, grant: 100 });
  return host.park();
}`)
		must(t, r.Tick(bg, start))
		wantState(t, j, "a", harness.Parked{})
		write := func(id harness.ScopeID, odds string) {
			t.Helper()
			must(t, j.Open(bg, scope(id)))
			_, err := j.Commit(bg, id, harness.Op{Seq: 1, Kind: harness.CommitOp, Digest: "d", At: start}, harness.Transition{
				Writes: []harness.Write{{ID: "odds/kmlm", Kind: "odds", Body: json.RawMessage(odds)}},
			})
			must(t, err)
			must(t, j.Lease(bg, id, "w", start, start.Add(time.Minute)))
			must(t, j.Settle(bg, id, "w", harness.Done{Result: json.RawMessage(`null`)}))
		}
		write("w1", `0.3`)
		must(t, r.Tick(bg, start.Add(time.Minute)))
		wantState(t, j, "a/odds/odds/kmlm@1", harness.Done{Result: json.RawMessage(`[0.3]`)})
		wantState(t, j, "a", harness.Parked{})
		write("w2", `0.62`)
		must(t, r.Tick(bg, start.Add(2*time.Minute)))
		must(t, r.Tick(bg, start.Add(3*time.Minute)))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`[{"from":"a/odds/odds/kmlm@2","note":"odds crossed","data":[0.62]}]`)})
	})

	t.Run("a commit with a field it does not have writes nothing", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  try {
    host.commit({ writes: [{ id: "decision/qqq", kind: "decision", body: "hold", refs: [{ to: { id: "rule/qqq", version: 1 } }] }] });
  } catch (err) {
    return err.message;
  }
  return "written";
}`)
		must(t, r.Run(bg, "a", start))
		s, err := j.Scope(bg, "a")
		must(t, err)
		done, ok := s.State.(harness.Done)
		if !ok || !strings.Contains(string(done.Result), `unknown field \"refs\"`) {
			t.Errorf("state = %+v", s.State)
		}
		records, err := j.Records(bg, harness.Query{ID: "decision/qqq"})
		must(t, err)
		if len(records) != 0 {
			t.Errorf("records = %+v", records)
		}
	})

	t.Run("a stale commit is caught in the program", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  try {
    host.commit({
      writes: [{ id: "counter", kind: "counter", body: 100 }],
      reads: [{ id: "counter", version: 1 }],
    });
  } catch (err) {
    if (err.stale) return "stale";
    throw err;
  }
  return "written";
}`)
		seed := harness.Runner{Journal: j, Engine: local.Engine{program: func(ctx context.Context, run *harness.Run, _ json.RawMessage) (json.RawMessage, error) {
			for range 2 {
				if _, err := run.Commit(ctx, harness.Transition{Writes: []harness.Write{{ID: "counter", Kind: "counter", Body: json.RawMessage(`1`)}}}); err != nil {
					return nil, err
				}
			}
			return json.RawMessage(`0`), nil
		}}}
		must(t, j.Open(bg, scope("seed")))
		must(t, seed.Run(bg, "seed", start))
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`"stale"`)})
	})

	t.Run("a rerun of other code faults", func(t *testing.T) {
		j, _ := setup(t, counter)
		ctx, crash := context.WithCancel(bg)
		crashing := harness.Runner{Journal: crashAfterCommit{j, crash}, Engine: engine(counter)}
		if err := crashing.Run(ctx, "a", start); !errors.Is(err, context.Canceled) {
			t.Fatalf("crashed Run = %v", err)
		}
		other := harness.Runner{Journal: j, Engine: engine(`function main(input, host) { host.query({ kind: "counter" }); return 0; }`)}
		must(t, other.Run(bg, "a", start))
		wantFault(t, j, "a", "diverged at operation 1")
	})

	t.Run("dialog", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  const messages = [{ role: "user", text: "Where is " + input.ticker + "?" }];
  const functions = [{ name: "trend", description: "Reads a fund.", input: { type: "object" } }];
  const reply = host.dialog({ model: "m", system: "s", functions, messages, maxTokens: 100 });
  return { calls: reply.calls, cost: reply.cost, turns: [...messages, reply.message].length };
}`)
		var got harness.Prompt
		r.Model = local.Model(func(_ context.Context, p harness.Prompt, _ func(harness.Delta)) (harness.Reply, error) {
			got = p
			calls := []harness.Call{{ID: "c1", Name: "trend", Input: json.RawMessage(`{"ticker":"QQQ"}`)}}
			return harness.Reply{Message: harness.Message{Role: "assistant", Turn: json.RawMessage(`[]`)}, Stop: harness.StopEnd, Calls: calls, Cost: 9}, nil
		})
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`{"calls":[{"id":"c1","name":"trend","input":{"ticker":"QQQ"}}],"cost":9,"turns":2}`)})
		if got.Messages[0].Text != "Where is QQQ?" || got.Functions[0].Name != "trend" || got.MaxTokens != 100 {
			t.Errorf("prompt = %+v", got)
		}
	})

	t.Run("tool", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  const trend = host.tool("trend", { ticker: input.ticker });
  try {
    host.tool("trend", { ticker: "XYZ" });
  } catch (err) {
    if (!err.failed) throw err;
    return { above: trend.above, failed: err.message };
  }
}`)
		r.Tools = local.Tools{"trend": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
			if string(input) != `{"ticker":"QQQ"}` {
				return harness.ToolResult{Failed: "no data for XYZ"}, nil
			}
			return harness.ToolResult{Output: json.RawMessage(`{"above":true}`)}, nil
		}}
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`{"above":true,"failed":"no data for XYZ"}`)})
	})

	t.Run("spawn and join", func(t *testing.T) {
		j, r := setup(t, `
function main(input, host) {
  const ok = host.spawn({ program: { name: "double", version: "v1" }, input: 21, grant: 1000 });
  const bad = host.spawn({ program: { name: "double", version: "v1" }, input: "x", grant: 1000 });
  let failed = "";
  try {
    host.join(bad);
  } catch (err) {
    if (!err.failed) throw err;
    failed = err.message;
  }
  return { doubled: host.join(ok), failed };
}`)
		e := r.Engine.(v8.Engine)
		e.Programs[harness.Program{Name: "double", Version: "v1"}] = `
function main(n) {
  if (typeof n !== "number") throw new Error("not a number");
  return 2 * n;
}`
		for range 4 {
			must(t, r.Tick(bg, start))
		}
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`{"doubled":42,"failed":"a/2 faulted: Error: not a number"}`)})
	})

	t.Run("faults", func(t *testing.T) {
		for _, c := range []struct{ name, source, fault string }{
			{"throws", `function main() { throw new Error("no data for QQQ"); }`, "no data for QQQ"},
			{"rejects", `async function main() { throw new Error("no data for QQQ"); }`, "no data for QQQ"},
			{"random", `function main() { return Math.random(); }`, "Math.random() differs on a rerun"},
			{"date", `function main() { return new Date(); }`, "new Date() differs on a rerun"},
			{"date now", `function main() { return Date.now(); }`, "Date.now() differs on a rerun"},
			{"never settles", `function main() { return new Promise(() => {}); }`, "never settles"},
			{"syntax", `function main( {`, "SyntaxError"},
		} {
			t.Run(c.name, func(t *testing.T) {
				j, r := setup(t, c.source)
				must(t, r.Run(bg, "a", start))
				wantFault(t, j, "a", c.fault)
			})
		}
	})

	t.Run("a module on the sdk", func(t *testing.T) {
		script, err := v8.Compile("check", `
import { record, scope } from "@harness/sdk";

export default function check(input: { ticker: string }) {
  const written = record.put("seen/" + input.ticker, "seen", { by: scope.id, parent: scope.parent });
  return { body: record.get(written.id)?.body, at: scope.now().toISOString() };
}`)
		must(t, err)
		j, r := setup(t, script)
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`{"body":{"by":"a","parent":""},"at":"2026-11-24T14:30:00.000Z"}`)})
		wantOps(t, j, "a", harness.CommitOp, harness.QueryOp, harness.ClockOp)
	})

	t.Run("a module calls glud's tools through market", func(t *testing.T) {
		script, err := v8.Compile("check", `
import { market } from "@harness/market";

export default function check(input: { ticker: string }) {
  const state = market.portfolio.get_state({ portfolio_id: "main", effective_at: "2026-11-24T14:30:00Z", known_at: "2026-11-24T14:30:00Z" });
  const found = market.search("risk.measure");
  if (!found.startsWith("/** The risk of any mix of funds") || !found.includes("market.risk.measure(input: RiskMeasureInput): RiskMeasureOutput;")) throw new Error(found);
  return { trend: market.trend({ ticker: input.ticker }).state, day: market.day(), state };
}`)
		must(t, err)
		j, r := setup(t, script)
		var calls []string
		r.Tools = local.Tools{
			"trend": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
				calls = append(calls, "trend "+string(input))
				return harness.ToolResult{Output: json.RawMessage(`{"state":"above"}`)}, nil
			},
			"day": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
				calls = append(calls, "day "+string(input))
				return harness.ToolResult{Output: json.RawMessage(`{"items":[]}`)}, nil
			},
			"get_portfolio_state": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
				calls = append(calls, "get_portfolio_state "+string(input))
				return harness.ToolResult{Output: json.RawMessage(`{"positions":[]}`)}, nil
			},
		}
		must(t, r.Run(bg, "a", start))
		wantState(t, j, "a", harness.Done{Result: json.RawMessage(`{"trend":"above","day":{"items":[]},"state":{"positions":[]}}`)})
		want := []string{
			`get_portfolio_state {"portfolio_id":"main","effective_at":"2026-11-24T14:30:00Z","known_at":"2026-11-24T14:30:00Z"}`,
			`trend {"ticker":"QQQ"}`,
			`day {}`,
		}
		if !slices.Equal(calls, want) {
			t.Errorf("calls = %q, want %q", calls, want)
		}
	})

	t.Run("a module imports only the sdk", func(t *testing.T) {
		_, err := v8.Compile("check", `import { readFileSync } from "fs"; export default () => readFileSync("x");`)
		if err == nil || !strings.Contains(err.Error(), `Could not resolve "fs"`) {
			t.Errorf("Compile = %v", err)
		}
	})

	t.Run("a cancelled context stops a loop and leaves the scope runnable", func(t *testing.T) {
		j, r := setup(t, `function main() { for (;;) {} }`)
		ctx, cancel := context.WithTimeout(bg, 100*time.Millisecond)
		defer cancel()
		if err := r.Run(ctx, "a", start); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Run = %v", err)
		}
		wantState(t, j, "a", harness.Runnable{})
	})
}

func engine(source string) v8.Engine {
	return v8.Engine{Programs: map[harness.Program]string{program: source}}
}

// setup opens scope "a" of source on a new journal.
func setup(t *testing.T, source string) (*local.Journal, harness.Runner) {
	t.Helper()
	j := &local.Journal{}
	must(t, j.Open(bg, scope("a")))
	return j, harness.Runner{Journal: j, Engine: engine(source)}
}

func scope(id harness.ScopeID) harness.Scope {
	return harness.Scope{ID: id, Program: program, Input: json.RawMessage(`{"ticker":"QQQ"}`), Grant: 250_000, State: harness.Runnable{}}
}

// crashAfterCommit cancels the attempt once a commit is journaled: a crash
// between the commit and the end of the program.
type crashAfterCommit struct {
	harness.Journal
	crash func()
}

func (j crashAfterCommit) Commit(ctx context.Context, id harness.ScopeID, op harness.Op, t harness.Transition) (harness.Committed, error) {
	committed, err := j.Journal.Commit(ctx, id, op, t)
	j.crash()
	return committed, err
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantState(t *testing.T, j harness.Journal, id harness.ScopeID, want harness.State) {
	t.Helper()
	s, err := j.Scope(bg, id)
	must(t, err)
	if !reflect.DeepEqual(s.State, want) {
		t.Errorf("scope %s = %+v, want %+v", id, s.State, want)
	}
}

func wantFault(t *testing.T, j harness.Journal, id harness.ScopeID, part string) {
	t.Helper()
	s, err := j.Scope(bg, id)
	must(t, err)
	if f, ok := s.State.(harness.Faulted); !ok || !strings.Contains(f.Reason, part) {
		t.Errorf("scope %s is %+v, want a fault with %q", id, s.State, part)
	}
}

func wantOps(t *testing.T, j harness.Journal, id harness.ScopeID, kinds ...harness.OpKind) {
	t.Helper()
	ops, err := j.Ops(bg, id)
	must(t, err)
	got := make([]harness.OpKind, len(ops))
	for i, op := range ops {
		got[i] = op.Kind
	}
	if !reflect.DeepEqual(got, kinds) {
		t.Errorf("ops = %v, want %v", got, kinds)
	}
}
