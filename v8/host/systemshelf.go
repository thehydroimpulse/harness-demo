package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
	"github.com/thehydroimpulse/harness-demo/v8/systems"
)

// SystemShelf is where drafts of a person's trading systems go live: their
// own record system/<user>/<name>. A draft is checked by backtesting it and
// the live system over the same sessions with glud's backtest tool, as the
// person: once on the years the change could be tuned on and once on the
// years held out. It passes when, on the held out years, it raises the yearly
// rate without a deeper worst drop, or cuts the worst drop without a lower
// yearly rate.
type SystemShelf struct {
	Systems OwnSystems
	Tools   harness.Tools
}

// Spans are the sessions a system's draft is backtested over: the years a
// change is tuned on, then the years held out.
var Spans = []struct {
	Label     string
	From      string
	Through   string
	IsHeldOut bool
}{
	{Label: "2015 to 2021", From: "2015-01-02", Through: "2021-12-31"},
	{Label: "2022 on", From: "2022-01-03", IsHeldOut: true},
}

// Live returns person's system name as it is now.
func (s SystemShelf) Live(ctx context.Context, person harness.PersonID, name string) (compose.Source, error) {
	kept, err := ownRecords(ctx, s.Systems.Journal, string(person), harness.Query{ID: SystemID(string(person), name)})
	if err != nil {
		return compose.Source{}, err
	}
	if len(kept) == 0 {
		return compose.Source{}, fmt.Errorf("%w: no system %s", compose.ErrNotFound, name)
	}
	var system OwnSystem
	if err := json.Unmarshal(kept[0].Body, &system); err != nil {
		return compose.Source{}, err
	}
	return compose.Source{Version: strconv.Itoa(kept[0].Version), Text: system.Source}, nil
}

// Compile returns why source does not compile, or nil.
func (SystemShelf) Compile(name, source string) error {
	_, err := systems.Compile(name, source)
	return err
}

// Check backtests source and the live system over each span.
func (s SystemShelf) Check(ctx context.Context, person harness.PersonID, name, source string) (compose.Check, error) {
	live, err := s.Live(ctx, person, name)
	if err != nil {
		return compose.Check{}, err
	}
	check := compose.Check{Changes: []compose.Change{}}
	for _, span := range Spans {
		b := compose.Backtest{Label: span.Label}
		for _, run := range []struct {
			source string
			scores *compose.Scores
		}{{live.Text, &b.Live}, {source, &b.Draft}} {
			scores, err := s.backtest(ctx, person, run.source, span.From, span.Through)
			if err != nil {
				var failed toolFailure
				if errors.As(err, &failed) {
					check.Failed = err.Error()
					return check, nil
				}
				return compose.Check{}, err
			}
			*run.scores = scores
		}
		check.Backtests = append(check.Backtests, b)
		if span.IsHeldOut && !isBetter(b.Draft, b.Live) {
			check.Failed = "it trades no better than live from " + span.From[:4] + " on"
		}
	}
	return check, nil
}

// isBetter reports whether draft raises the yearly rate without a deeper
// worst drop, or cuts the worst drop without a lower yearly rate.
func isBetter(draft, live compose.Scores) bool {
	switch {
	case draft.Annual > live.Annual:
		return draft.MaxDrawdown <= live.MaxDrawdown
	case draft.MaxDrawdown < live.MaxDrawdown:
		return draft.Annual >= live.Annual
	}
	return false
}

// toolFailure is why a tool call failed, which fails a check rather than
// the request.
type toolFailure string

func (f toolFailure) Error() string { return string(f) }

// backtest backtests source from from through through, as person.
func (s SystemShelf) backtest(ctx context.Context, person harness.PersonID, source, from, through string) (compose.Scores, error) {
	in := map[string]string{"system": source, "from": from}
	if through != "" {
		in["through"] = through
	}
	input, _ := json.Marshal(in)
	result, err := s.Tools.Call(ctx, harness.ToolCall{Name: "backtest", Input: input, Owner: person})
	if err != nil {
		return compose.Scores{}, err
	}
	if result.Failed != "" {
		return compose.Scores{}, toolFailure(result.Failed)
	}
	var out glud.BacktestResult
	if err := json.Unmarshal(result.Output, &out); err != nil {
		return compose.Scores{}, err
	}
	return compose.Scores{Annual: float64(out.Scores.Annual), MaxDrawdown: float64(out.Scores.MaxDrawdown), Turnover: float64(out.Scores.Turnover)}, nil
}

// Ship keeps source as person's next version of their system name, with the
// dollars behind it as they were.
func (s SystemShelf) Ship(ctx context.Context, person harness.PersonID, name, source string, now time.Time) (string, error) {
	kept, err := ownRecords(ctx, s.Systems.Journal, string(person), harness.Query{ID: SystemID(string(person), name)})
	if err != nil {
		return "", err
	}
	if len(kept) == 0 {
		return "", fmt.Errorf("%w: no system %s", compose.ErrNotFound, name)
	}
	var system OwnSystem
	if err := json.Unmarshal(kept[0].Body, &system); err != nil {
		return "", err
	}
	written, err := s.Systems.Save(ctx, person, name, source, system.Amount, now)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(written.Version), nil
}
