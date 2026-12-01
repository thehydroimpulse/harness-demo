package host_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestSystemShelf backtests a draft next to the live system over each span,
// as the person, passes it only when it trades better from 2022 on, and ships
// it as the person's next version with the amount kept.
func TestSystemShelf(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	systems := host.OwnSystems{Journal: j, Timeout: 10 * time.Second}
	const live = `export const universe = ["QQQ", "BIL"];
export default (at) => (at.close("QQQ") > at.sma("QQQ", 200) ? { QQQ: 1 } : { BIL: 1 });`
	if _, err := systems.Save(ctx, "u1", "trend", live, glud.MustDec("25000"), now); err != nil {
		t.Fatal(err)
	}

	// The fake backtest scores a source by the line it holds above: 150 days
	// trades better than 200, and 100 days trades worse.
	var owners []harness.PersonID
	tools := ownerTools{Tools: local.Tools{"backtest": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
		var in struct{ System, From string }
		_ = json.Unmarshal(input, &in)
		scores := glud.Scores{Annual: 0.10, MaxDrawdown: 0.30}
		switch {
		case strings.Contains(in.System, "150"):
			scores = glud.Scores{Annual: 0.12, MaxDrawdown: 0.25}
		case strings.Contains(in.System, "100"):
			scores = glud.Scores{Annual: 0.08, MaxDrawdown: 0.35}
		case strings.Contains(in.System, "throw"):
			return harness.ToolResult{Failed: "SystemError: line 2"}, nil
		}
		out, _ := json.Marshal(glud.BacktestResult{Scores: scores})
		return harness.ToolResult{Output: out}, nil
	}}, owners: &owners}
	shelf := host.SystemShelf{Systems: systems, Tools: tools}

	better := strings.ReplaceAll(live, "200", "150")
	check, err := shelf.Check(ctx, "u1", "trend", better)
	if err != nil || !check.IsPassing() || len(check.Backtests) != 2 || check.Backtests[1].Draft.Annual != 0.12 || check.Backtests[1].Live.Annual != 0.10 {
		t.Errorf("a better draft: %+v %v, want it passing with both spans", check, err)
	}
	for _, o := range owners {
		if o != "u1" {
			t.Errorf("backtested as %q, want u1", o)
		}
	}
	if check, err := shelf.Check(ctx, "u1", "trend", strings.ReplaceAll(live, "200", "100")); err != nil || check.IsPassing() || !strings.Contains(check.Failed, "2022") {
		t.Errorf("a worse draft: %+v %v, want it failed on the held out years", check, err)
	}
	if check, err := shelf.Check(ctx, "u1", "trend", live+"\n// throw"); err != nil || check.Failed != "SystemError: line 2" {
		t.Errorf("a draft whose backtest fails: %+v %v, want the tool's failure", check, err)
	}
	if _, err := shelf.Live(ctx, "u2", "trend"); err == nil {
		t.Error("u2 read u1's system")
	}

	if _, err := shelf.Ship(ctx, "u1", "trend", better, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	shipped, err := shelf.Live(ctx, "u1", "trend")
	if err != nil || shipped.Text != better || shipped.Version != "2" {
		t.Errorf("after ship: %+v %v, want version 2 with the draft", shipped, err)
	}
	records, _ := j.Records(ctx, harness.Query{ID: host.SystemID("u1", "trend")})
	var sys host.OwnSystem
	if len(records) != 1 || json.Unmarshal(records[0].Body, &sys) != nil || sys.Amount.String() != "25000" {
		t.Errorf("shipped %+v, want the amount kept", records)
	}
}

// ownerTools records who each tool call is made as.
type ownerTools struct {
	harness.Tools
	owners *[]harness.PersonID
}

func (t ownerTools) Call(ctx context.Context, c harness.ToolCall) (harness.ToolResult, error) {
	*t.owners = append(*t.owners, c.Owner)
	return t.Tools.Call(ctx, c)
}
