package render

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// tools returns two jobs for jobs and fails every other tool.
type tools struct{ calls []harness.ToolCall }

func (t *tools) Call(_ context.Context, c harness.ToolCall) (harness.ToolResult, error) {
	t.calls = append(t.calls, c)
	if c.Name != "jobs" {
		return harness.ToolResult{Failed: c.Name + " is not allowed"}, nil
	}
	return harness.ToolResult{Output: json.RawMessage(`{"jobs":[{"name":"closes","state":"succeeded"},{"name":"edgar","state":"failed","error":"503 from the index"}]}`)}, nil
}

func render(t *testing.T, source string) (views.Drawing, *tools) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fake := &tools{}
	d, err := Renderer{Tools: fake}.Render(ctx, "u1", "jobs", source)
	if err != nil {
		t.Fatal(err)
	}
	return d, fake
}

func TestRenderJobs(t *testing.T) {
	d, fake := render(t, views.Example)
	outline := strings.Join(views.Outline(d.Tree), "\n")
	if d.Failed != "" || !strings.Contains(outline, `"closes"`) || !strings.Contains(outline, `"edgar"`) {
		t.Fatalf("jobs drew %q:\n%s", d.Failed, outline)
	}
	if len(fake.calls) == 0 || fake.calls[0].Owner != "u1" {
		t.Errorf("reads %+v, want jobs as u1", fake.calls)
	}
}

func TestRenderFailures(t *testing.T) {
	for _, c := range []struct{ name, source, failed string }{
		{"throws", `export default function V() { throw new Error("no rows"); }`, "no rows"},
		{"exports none", `export const x = 1;`, "exports no component"},
		{"refused read", `import { Text, useTool } from "@harness/view"; export default function V() { const r = useTool("risk"); return <Text>{r.error ?? "reading"}</Text>; }`, ""},
	} {
		d, _ := render(t, c.source)
		check := views.NewCheck(d, views.Drawing{})
		if c.failed == "" {
			if !strings.Contains(strings.Join(views.Outline(d.Tree), "\n"), "risk is not allowed") {
				t.Errorf("%s: drew %v, want the read's error", c.name, views.Outline(d.Tree))
			}
			continue
		}
		if !strings.Contains(check.Failed, c.failed) || check.IsPassing() {
			t.Errorf("%s: %+v, want failed with %q", c.name, check, c.failed)
		}
	}
}

func TestRenderRefusesActions(t *testing.T) {
	d, fake := render(t, `import { Text, useAction } from "@harness/view"; import { useEffect } from "react"; export default function V() { const a = useAction("run_job"); useEffect(() => void a.run({ name: "edgar" }), []); return <Text>{a.error ?? "started"}</Text>; }`)
	if len(fake.calls) != 0 || !strings.Contains(strings.Join(views.Outline(d.Tree), "\n"), "only reads") {
		t.Errorf("calls %+v, drew %v", fake.calls, views.Outline(d.Tree))
	}
}

func TestRenderStops(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := Renderer{Tools: &tools{}}.Render(ctx, "u1", "loop", `export default function V() { for (;;) {} }`)
	if err == nil {
		t.Fatal("a view that never returns drew")
	}
}
