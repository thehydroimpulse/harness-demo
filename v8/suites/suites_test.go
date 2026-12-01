package suites_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// TestSuites runs each suite on its held replies, for free, and gates the
// report next to the kept one. A change to a program or a prompt that the
// replies do not hold fails here, until the suite is recorded again with go
// run ./cmd/eval -suite <name> -live -record, which keeps the report when
// it passes.
func TestSuites(t *testing.T) {
	for _, name := range suites.Names {
		t.Run(name, func(t *testing.T) { replaySuite(t, name) })
	}
}

func replaySuite(t *testing.T, name string) {
	suite, err := suites.Named(name)
	if err != nil {
		t.Fatal(err)
	}
	replies, err := suites.HeldReplies(name, nil)
	if err != nil {
		t.Fatal(err)
	}
	kept, ok, err := suites.KeptReport(name)
	if err != nil || !ok {
		t.Fatalf("no kept report: %v", err)
	}
	r, err := suites.Runner(replies)
	if err != nil {
		t.Fatal(err)
	}
	params := suites.Params()
	report, err := r.Run(context.Background(), "replay", suite, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range report.Results {
		if strings.Contains(res.Reason, "no reply is held") {
			t.Errorf("%s: %s", res.Case, res.Reason)
		}
	}
	if v := (evals.Gate{}).Compare(kept, report); !v.Passed {
		t.Errorf("holdout %d/%d, kept %d/%d, lost %v", v.Candidate.Passed, v.Candidate.Cases, v.Live.Passed, v.Live.Cases, v.Lost)
	}
	if got, want := report.Scores[evals.Dev], kept.Scores[evals.Dev]; got.Passed < want.Passed {
		t.Errorf("dev %d/%d, kept %d/%d", got.Passed, got.Cases, want.Passed, want.Cases)
	}
	if held, live := replies.Counts(); live != 0 || held != report.Dialogs {
		t.Errorf("%d held and %d live replies for %d dialogs", held, live, report.Dialogs)
	}
}

// A market case runs on the person's goal as it stands, even when its real
// run's input named no goal.
func TestMarketGoal(t *testing.T) {
	goal := harness.Record{ID: "goal/market/u1", Version: 3, Kind: "goal", Body: json.RawMessage(`{"charter":"c","grant":1}`)}
	suite := suites.Market([]evals.Case{
		{ID: "c", Input: json.RawMessage(`{"sub":"open","events":[]}`)},
		{ID: "step", Input: json.RawMessage(`{"code":"return 1"}`)},
	}, goal)
	if len(suite.Cases) != 1 {
		t.Fatalf("cases %+v, where a step's case is left out", suite.Cases)
	}
	var input struct {
		Sub  string                `json:"sub"`
		Goal harness.RecordVersion `json:"goal"`
	}
	if err := json.Unmarshal(suite.Cases[0].Input, &input); err != nil || input.Sub != "open" || input.Goal != goal.Exact() {
		t.Fatalf("input %s, %v", suite.Cases[0].Input, err)
	}
}
