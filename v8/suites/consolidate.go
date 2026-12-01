package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

// Consolidate is the consolidate suite. Each case runs the consolidate
// program as a nightly wake of goal/memory.
func Consolidate() (evals.Suite, error) {
	cases, err := readJSONLines("consolidate/cases.jsonl")
	if err != nil {
		return evals.Suite{}, err
	}
	return evals.Suite{Name: "consolidate", Program: programs.Consolidate, Grant: 3_000_000, Cases: cases, Grader: consolidateGrader{}}, nil
}

// consolidateGrader grades the notes a consolidation leaves: for each subject
// a case expects, as notesGrader grades a memory case's notes, and the note
// with the current value refs an episode when the run wrote it.
type consolidateGrader struct{}

// consolidation is what a case of consolidate expects.
type consolidation struct {
	Memories []memory `json:"memories"`
}

func (consolidateGrader) Grade(ctx context.Context, c evals.Case, o evals.Outcome) (evals.Grade, error) {
	if o.Fault != "" {
		return evals.Grade{Reason: "faulted: " + o.Fault}, nil
	}
	var want consolidation
	if err := json.Unmarshal(c.Expected, &want); err != nil {
		return evals.Grade{}, err
	}
	notes, err := o.Journal.Records(ctx, harness.Query{Kind: "note"})
	if err != nil {
		return evals.Grade{}, err
	}
	for _, m := range want.Memories {
		if g := m.gradeNotes(notes); !g.Passed {
			return g, nil
		}
		current, _ := m.subjectNotes(notes)
		if slices.ContainsFunc(notes, func(n harness.Record) bool { return n.ID == current && n.Person != "" }) {
			// The case kept this note, and no episode changed it.
			continue
		}
		refs, err := o.Journal.Refs(ctx, current)
		if err != nil {
			return evals.Grade{}, err
		}
		if !slices.ContainsFunc(refs, func(r harness.Ref) bool { return strings.HasPrefix(string(r.To.ID), "episode/") }) {
			return evals.Grade{Reason: fmt.Sprintf("%s holds %s but refs no episode", current, m.Current)}, nil
		}
	}
	return evals.Grade{Passed: true, Reason: fmt.Sprintf("%d subjects hold their current value, each in a note that refs an episode", len(want.Memories))}, nil
}
