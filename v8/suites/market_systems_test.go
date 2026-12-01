package suites

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

// TestCheckSystemProposals passes a proposal that changes only a system's
// source and reads the version it changes, and fails one that reads nothing,
// changes the amount or does not compile.
func TestCheckSystemProposals(t *testing.T) {
	ctx := context.Background()
	const id = "system/u1/trend"
	body := func(source, amount string) json.RawMessage {
		b, _ := json.Marshal(map[string]any{"name": "trend", "source": source, "amount": amount, "universe": []string{"QQQ", "BIL"}})
		return b
	}
	const source = `export const universe = ["QQQ", "BIL"];
export default (at) => (at.close("QQQ") > at.sma("QQQ", 200) ? { QQQ: 1 } : { BIL: 1 });`
	changed := strings.Replace(source, "200", "180", 1)
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)

	for name, c := range map[string]struct {
		body  json.RawMessage
		reads bool
		want  string
	}{
		"only the source":    {body(changed, "25000"), true, ""},
		"reads nothing":      {body(changed, "25000"), false, "does not read"},
		"a new amount":       {body(changed, "50000"), true, "changes the name or amount"},
		"does not compile":   {body("export const universe = [", "25000"), true, "does not compile"},
		"no source in sight": {json.RawMessage(`{"name":"trend"}`), true, "needs a system's body"},
	} {
		t.Run(name, func(t *testing.T) {
			j := &local.Journal{}
			kept, err := (harness.Person{ID: "u1", Journal: j}).Commit(ctx, now, harness.Transition{Owner: "u1", Writes: []harness.Write{{ID: id, Kind: goals.SystemKind, Body: body(source, "25000")}}})
			if err != nil {
				t.Fatal(err)
			}
			tr := harness.Transition{Writes: []harness.Write{{ID: id, Kind: goals.SystemKind, Body: c.body}}}
			if c.reads {
				tr.Reads = kept
			}
			proposal, _ := json.Marshal(harness.Proposal{Transition: tr, Reason: "a shorter line", Status: harness.ProposalOpen})
			if err := j.Open(ctx, harness.Scope{ID: "goal/market/u1/close/1", Program: harness.Program{Name: "goal", Version: "v1"}, Owner: "u1"}); err != nil {
				t.Fatal(err)
			}
			if _, err := j.Commit(ctx, "goal/market/u1/close/1", harness.Op{Seq: 1, Kind: harness.CommitOp, Digest: "d", At: now}, harness.Transition{Writes: []harness.Write{{ID: "proposal/trend-180", Kind: harness.ProposalKind, Body: proposal}}}); err != nil {
				t.Fatal(err)
			}
			got := checkSystemProposals(ctx, j)
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Errorf("checkSystemProposals = %q, want %q", got, c.want)
			}
		})
	}
}

// TestCheckReplies fails while an open proposal's reply needs an answer, and
// passes once it is answered.
func TestCheckReplies(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	person := harness.Person{ID: "u1", Journal: j}
	body, _ := json.Marshal(harness.Proposal{Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market/u1", Kind: harness.GoalKind, Body: json.RawMessage(`{}`)}}}, Reason: "r", Status: harness.ProposalOpen})
	if _, err := person.Commit(ctx, now, harness.Transition{Owner: "u1", Writes: []harness.Write{{ID: "proposal/charter", Kind: harness.ProposalKind, Body: body}}}); err != nil {
		t.Fatal(err)
	}
	if got := checkReplies(ctx, j); got != "" {
		t.Fatalf("with no reply: %q", got)
	}
	if _, err := person.ReplyToProposal(ctx, now, "proposal/charter", "Why?"); err != nil {
		t.Fatal(err)
	}
	if got := checkReplies(ctx, j); !strings.Contains(got, "proposal/charter unanswered") {
		t.Fatalf("with a reply: %q", got)
	}
	answered, _ := json.Marshal(harness.Proposal{Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market/u1", Kind: harness.GoalKind, Body: json.RawMessage(`{}`)}}}, Reason: "r", Status: harness.ProposalOpen, Replies: []harness.ProposalReply{{By: "u1", Text: "Why?"}, {By: "goal/market/u1", Text: "Because."}}})
	if _, err := person.Commit(ctx, now, harness.Transition{Owner: "u1", Writes: []harness.Write{{ID: "proposal/charter", Kind: harness.ProposalKind, Body: answered}}}); err != nil {
		t.Fatal(err)
	}
	if got := checkReplies(ctx, j); got != "" {
		t.Fatalf("once answered: %q", got)
	}
}
