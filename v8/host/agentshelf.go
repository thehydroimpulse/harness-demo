package host

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// AgentShelf is where drafts of a person's agents go live: the charter of
// their goal. The market agent, named "market", is the only one so far. A
// draft is checked by running the goal's last finished wakes again, each on
// the draft and on the live charter, with the tool results the real runs
// got, and grading both as the market suite does. It passes when it fails
// no wake the live charter passes.
type AgentShelf struct {
	Journal harness.Journal
	// Model runs the replays. Without one, no draft passes.
	Model harness.Model
	// MaxCost bounds what one check spends on the model.
	MaxCost harness.Micro
	// Replays is how many past wakes a check runs again, 3 when zero.
	Replays int
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// maxCharter is the longest charter, in bytes.
const maxCharter = 40_000

// goal returns the record of person's agent name and the goal it holds.
func (s AgentShelf) goal(ctx context.Context, person harness.PersonID, name string) (harness.Record, harness.Goal, error) {
	if name != "market" {
		return harness.Record{}, harness.Goal{}, fmt.Errorf("%w: no agent %s", compose.ErrNotFound, name)
	}
	records, err := s.Journal.Records(ctx, harness.Query{ID: goals.Member{User: string(person)}.GoalID()})
	if err != nil {
		return harness.Record{}, harness.Goal{}, err
	}
	for _, r := range records {
		if r.Owner != "" && r.Owner != person {
			continue
		}
		var g harness.Goal
		if err := json.Unmarshal(r.Body, &g); err != nil {
			return harness.Record{}, harness.Goal{}, err
		}
		return r, g, nil
	}
	return harness.Record{}, harness.Goal{}, fmt.Errorf("%w: %s has no %s agent", compose.ErrNotFound, person, name)
}

// Live returns the charter of person's agent name.
func (s AgentShelf) Live(ctx context.Context, person harness.PersonID, name string) (compose.Source, error) {
	r, g, err := s.goal(ctx, person, name)
	if err != nil {
		return compose.Source{}, err
	}
	return compose.Source{Version: strconv.Itoa(r.Version), Text: g.Charter}, nil
}

// Compile returns why a charter cannot be kept, or nil.
func (AgentShelf) Compile(_, source string) error {
	switch {
	case strings.TrimSpace(source) == "":
		return errors.New("a charter has words")
	case len(source) > maxCharter:
		return fmt.Errorf("a charter is at most %d bytes", maxCharter)
	}
	return nil
}

// Check runs the agent's last wakes again on source and on the live charter.
func (s AgentShelf) Check(ctx context.Context, person harness.PersonID, name, source string) (compose.Check, error) {
	record, g, err := s.goal(ctx, person, name)
	if err != nil {
		return compose.Check{}, err
	}
	if s.Model == nil {
		return compose.Check{}, errors.New("no model to run the wakes again")
	}
	cases, labels, err := s.pastWakes(ctx, record.ID)
	if err != nil {
		return compose.Check{}, err
	}
	check := compose.Check{Changes: []compose.Change{}}
	if len(cases) == 0 {
		check.Failed = "it has no finished wakes to run again"
		return check, nil
	}
	g.Charter = source
	body, err := json.Marshal(g)
	if err != nil {
		return compose.Check{}, err
	}
	draft := record
	draft.Body = body

	budget := &Budget{Model: s.Model, Max: cmp.Or(s.MaxCost, 20_000_000)}
	runner, err := suites.Runner(budget)
	if err != nil {
		return compose.Check{}, err
	}
	id := s.now().UTC().Format("20060102T150405Z") + "-compose"
	live, err := runner.Run(ctx, id+"-live", suites.Market(cases, record), suites.Params())
	if err != nil {
		return compose.Check{}, err
	}
	candidate, err := runner.Run(ctx, id+"-draft", suites.Market(cases, draft), suites.Params())
	if err != nil {
		return compose.Check{}, err
	}
	for _, c := range cases {
		check.Replays = append(check.Replays, compose.Replay{Label: labels[c.ID], Live: replayOutcome(live, c.ID), Draft: replayOutcome(candidate, c.ID)})
	}
	if v := (evals.Gate{}).Compare(live, candidate); !v.Passed {
		check.Failed = fmt.Sprintf("it fails %d of the past wakes the live charter passes", len(v.Lost))
	}
	return check, nil
}

// pastWakes returns the last finished wakes of goal as held out cases, the
// newest first, with a label for each.
func (s AgentShelf) pastWakes(ctx context.Context, goal harness.RecordID) ([]evals.Case, map[string]string, error) {
	scopes, err := s.Journal.Runs(ctx, "goal", s.now().AddDate(0, 0, -14))
	if err != nil {
		return nil, nil, err
	}
	scopes = slices.DeleteFunc(scopes, func(sc harness.Scope) bool {
		_, isDone := sc.State.(harness.Done)
		return !isDone || !strings.HasPrefix(string(sc.Batch), "sub/"+string(goal)+"/")
	})
	slices.SortFunc(scopes, func(a, b harness.Scope) int { return b.OpenedAt.Compare(a.OpenedAt) })
	zone, err := time.LoadLocation(goals.Zone)
	if err != nil {
		return nil, nil, err
	}
	var cases []evals.Case
	labels := map[string]string{}
	for _, sc := range scopes {
		if len(cases) == cmp.Or(s.Replays, 3) {
			break
		}
		c, err := RunCase(ctx, s.Journal, sc.ID)
		if err != nil {
			continue
		}
		c.Split = evals.Holdout
		wake := string(sc.Batch)[strings.LastIndex(string(sc.Batch), "/")+1:]
		labels[c.ID] = sc.OpenedAt.In(zone).Format("Jan 2 3:04 PM") + " " + wake
		cases = append(cases, c)
	}
	return cases, labels, nil
}

// replayOutcome is how case id did in report.
func replayOutcome(report evals.Report, id string) compose.Outcome {
	i := slices.IndexFunc(report.Results, func(r evals.Result) bool { return r.Case == id })
	if i < 0 {
		return compose.Outcome{Reason: "it did not run"}
	}
	r := report.Results[i]
	o := compose.Outcome{IsPassing: r.Passed, Reason: cmp.Or(r.Fault, r.Reason)}
	if json.Unmarshal(r.Result, &o.Result) != nil {
		o.Result = string(r.Result)
	}
	return o
}

// Ship keeps source as the charter of person's agent name, as person: the
// goal is theirs from then on.
func (s AgentShelf) Ship(ctx context.Context, person harness.PersonID, name, source string, now time.Time) (string, error) {
	record, g, err := s.goal(ctx, person, name)
	if err != nil {
		return "", err
	}
	g.Charter = source
	t, err := g.Transition()
	if err != nil {
		return "", err
	}
	t.Owner = record.Owner
	t.Reads = []harness.RecordVersion{record.Exact()}
	versions, err := harness.Person{ID: person, Journal: s.Journal}.Commit(ctx, now, t)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(versions[0].Version), nil
}

func (s AgentShelf) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
