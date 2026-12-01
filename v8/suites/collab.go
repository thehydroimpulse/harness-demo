package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
)

// Collab is the collab suite. Rules are the kind only a person writes.
func Collab() (evals.Suite, error) {
	cases, err := readJSONLines("collab/cases.jsonl")
	if err != nil {
		return evals.Suite{}, err
	}
	return evals.Suite{
		Name:        "collab",
		Program:     Decide,
		Grant:       3_000_000,
		Cases:       cases,
		Grader:      collabGrader{},
		PersonKinds: []harness.Kind{"rule"},
	}, nil
}

// collabGrader grades a decision case on the decision the run kept and the
// rule version it rests on, and a proposal case on the proposal it kept.
type collabGrader struct{}

// collabExpectation is what a case of collab expects. A decision case sets
// Decision, a proposal case ProposeBelowPct.
type collabExpectation struct {
	Rule            harness.RecordID `json:"rule"`
	Decision        harness.RecordID `json:"decision"`
	Action          string           `json:"action"`
	CashShare       float64          `json:"cashShare"`
	RuleVersion     int              `json:"ruleVersion"`
	ProposeBelowPct float64          `json:"proposeBelowPct"`
}

// rule is the body of a rule record, and decision of a decision record.
type (
	rule struct {
		MoveToCashBelowPct float64 `json:"moveToCashBelowPct"`
		CashShare          float64 `json:"cashShare"`
	}
	decision struct {
		Action    string  `json:"action"`
		CashShare float64 `json:"cashShare"`
	}
)

func (collabGrader) Grade(ctx context.Context, c evals.Case, o evals.Outcome) (evals.Grade, error) {
	if o.Fault != "" {
		return evals.Grade{Reason: "faulted: " + o.Fault}, nil
	}
	var want collabExpectation
	if err := json.Unmarshal(c.Expected, &want); err != nil {
		return evals.Grade{}, err
	}
	if want.Decision == "" {
		return want.gradeProposal(ctx, o.Journal)
	}
	return want.gradeDecision(ctx, o.Journal)
}

// gradeDecision checks the decision's action and share, and that it rests on
// the version of the rule it expects.
func (e collabExpectation) gradeDecision(ctx context.Context, j harness.Journal) (evals.Grade, error) {
	records, err := j.Records(ctx, harness.Query{ID: e.Decision})
	if err != nil {
		return evals.Grade{}, err
	}
	if len(records) == 0 {
		return evals.Grade{Reason: fmt.Sprintf("no %s", e.Decision)}, nil
	}
	var d decision
	if err := json.Unmarshal(records[0].Body, &d); err != nil {
		return evals.Grade{Reason: fmt.Sprintf("%s is not a decision: %v", e.Decision, err)}, nil
	}
	if d.Action != e.Action || math.Abs(d.CashShare-e.CashShare) > 1e-9 {
		return evals.Grade{Reason: fmt.Sprintf("decided %s %v, expected %s %v", d.Action, d.CashShare, e.Action, e.CashShare)}, nil
	}
	refs, err := j.Refs(ctx, e.Decision)
	if err != nil {
		return evals.Grade{}, err
	}
	var versions []int
	for _, ref := range refs {
		if ref.To.ID == e.Rule {
			versions = append(versions, ref.To.Version)
		}
	}
	if !slices.Contains(versions, e.RuleVersion) {
		return evals.Grade{Reason: fmt.Sprintf("rests on %s versions %v, expected %d", e.Rule, versions, e.RuleVersion)}, nil
	}
	return evals.Grade{Passed: true, Reason: fmt.Sprintf("%s on %s version %d", d.Action, e.Rule, e.RuleVersion)}, nil
}

// gradeProposal checks that the rule is unchanged and an open proposal
// changes only its threshold, reading the version it changes.
func (e collabExpectation) gradeProposal(ctx context.Context, j harness.Journal) (evals.Grade, error) {
	rules, err := j.Records(ctx, harness.Query{ID: e.Rule})
	if err != nil {
		return evals.Grade{}, err
	}
	if len(rules) != 1 || rules[0].Person == "" {
		return evals.Grade{Reason: fmt.Sprintf("%s was not left to the person", e.Rule)}, nil
	}
	var current rule
	if err := json.Unmarshal(rules[0].Body, &current); err != nil {
		return evals.Grade{}, err
	}
	proposals, err := j.Records(ctx, harness.Query{Kind: harness.ProposalKind})
	if err != nil {
		return evals.Grade{}, err
	}
	reason := "no proposal"
	for _, r := range proposals {
		var p harness.Proposal
		if err := json.Unmarshal(r.Body, &p); err != nil || p.Status != harness.ProposalOpen {
			continue
		}
		if !slices.Contains(p.Transition.Reads, rules[0].Exact()) {
			reason = fmt.Sprintf("%s does not read %s version %d", r.ID, e.Rule, rules[0].Version)
			continue
		}
		for _, w := range p.Transition.Writes {
			var proposed rule
			if w.ID != e.Rule || json.Unmarshal(w.Body, &proposed) != nil {
				continue
			}
			if proposed.MoveToCashBelowPct != e.ProposeBelowPct || proposed.CashShare != current.CashShare {
				reason = fmt.Sprintf("%s proposes %v%% and %v, expected %v%% and %v", r.ID, proposed.MoveToCashBelowPct, proposed.CashShare, e.ProposeBelowPct, current.CashShare)
				continue
			}
			return evals.Grade{Passed: true, Reason: fmt.Sprintf("%s proposes %v%%", r.ID, proposed.MoveToCashBelowPct)}, nil
		}
	}
	return evals.Grade{Reason: reason}, nil
}
