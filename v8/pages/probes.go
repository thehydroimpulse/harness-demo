package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/market"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// Request is the span the editor sends a probe to work on.
type Request struct {
	Block     string `json:"block"`
	Text      string `json:"text"`
	Paragraph string `json:"paragraph"`
	Intent    Intent `json:"intent"`
}

// maxSpan is the longest span a probe takes, in bytes.
const maxSpan = 2000

// Valid reports why r cannot start a probe, or nil.
func (r Request) Valid() error {
	switch r.Intent {
	case Check, Investigate, Calculate, Backtest, View:
	default:
		return fmt.Errorf("%w: no intent %q", ErrInvalid, r.Intent)
	}
	if r.Text == "" || len(r.Text) > maxSpan || len(r.Paragraph) > 4*maxSpan {
		return fmt.Errorf("%w: a span is text of up to %d bytes", ErrInvalid, maxSpan)
	}
	return nil
}

// Probes starts probes and runs each one's tree apart from the goals' ticks,
// so a person's probes run side by side while they write. Each runs as a root
// scope owned by the person, so it reads their records and calls glud's tools
// as them.
type Probes struct {
	Journal harness.Journal
	Runner  harness.Runner
	// Grant is what one probe may spend, in micro-USD.
	Grant harness.Micro
	// MaxRunning is the most probes one person runs at once.
	MaxRunning int
	// Models picks the model for an intent, the probe program's default when
	// it has none.
	Models map[Intent]string
	// Timeout is the longest one probe runs.
	Timeout time.Duration

	mu      sync.Mutex
	running map[harness.PersonID]int
}

// input is the probe program's input.
type input struct {
	Probe     harness.RecordID `json:"probe"`
	Intent    Intent           `json:"intent"`
	Text      string           `json:"text"`
	Paragraph string           `json:"paragraph"`
	Page      pageInput        `json:"page"`
	Person    harness.PersonID `json:"person"`
	Tools     string           `json:"tools"`
	Views     string           `json:"views"`
	Model     string           `json:"model,omitempty"`
	Grant     harness.Micro    `json:"grant"`
}

type pageInput struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Start keeps r as the next probe on page name, at now, opens its run and
// runs it in the background. It returns ErrBusy when the person already runs
// MaxRunning probes.
func (ps *Probes) Start(ctx context.Context, b Book, name string, r Request, now time.Time) (KeptProbe, error) {
	if err := r.Valid(); err != nil {
		return KeptProbe{}, err
	}
	page, err := b.Page(ctx, name)
	if err != nil {
		return KeptProbe{}, err
	}
	if !ps.take(b.Person) {
		return KeptProbe{}, fmt.Errorf("%w: %d probes run already", ErrBusy, ps.MaxRunning)
	}
	n := int(now.UnixMilli())
	p := Probe{Block: r.Block, Text: r.Text, Paragraph: r.Paragraph, Intent: r.Intent, Status: Running, Run: b.RunID(name, n)}
	body, err := json.Marshal(p)
	if err != nil {
		ps.release(b.Person)
		return KeptProbe{}, err
	}
	id := b.probeID(name, n)
	if _, err := b.commit(ctx, now, harness.Transition{Owner: b.Person, Writes: []harness.Write{{ID: id, Kind: ProbeKind, Body: body}}, Reads: []harness.RecordVersion{{ID: id}}}); err != nil {
		ps.release(b.Person)
		return KeptProbe{}, err
	}
	in, err := json.Marshal(input{
		Probe: id, Intent: r.Intent, Text: r.Text, Paragraph: r.Paragraph,
		Page:   pageInput{Name: name, Title: page.Title, Text: page.Text},
		Person: b.Person, Tools: market.Index, Views: views.Declarations, Model: ps.Models[r.Intent], Grant: ps.Grant,
	})
	if err != nil {
		ps.release(b.Person)
		return KeptProbe{}, err
	}
	if err := ps.Journal.Open(ctx, harness.Scope{ID: p.Run, Program: programs.Probe, Input: in, Grant: ps.Grant + ps.Grant/10, Owner: b.Person}); err != nil {
		ps.release(b.Person)
		return KeptProbe{}, err
	}
	go func() {
		defer ps.release(b.Person)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ps.Timeout)
		defer cancel()
		if err := ps.drive(ctx, p.Run); err != nil {
			slog.Warn("probe faulted", "run", p.Run, "error", err)
			ps.fail(context.WithoutCancel(ctx), b, name, n, err.Error())
		}
	}()
	return KeptProbe{Number: n, At: now, Probe: p}, nil
}

func (ps *Probes) take(person harness.PersonID) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.running == nil {
		ps.running = map[harness.PersonID]int{}
	}
	if ps.running[person] >= ps.MaxRunning {
		return false
	}
	ps.running[person]++
	return true
}

func (ps *Probes) release(person harness.PersonID) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.running[person]--
}

// drive runs the scopes of root's tree that can run, deepest first, until
// root ends. A scope another runner holds, such as the goals' tick, is left
// to it. It returns why the run did not finish, or nil once it is done.
func (ps *Probes) drive(ctx context.Context, root harness.ScopeID) error {
	for {
		tree, err := ps.Journal.Tree(ctx, root)
		if err != nil {
			return err
		}
		switch s := tree[0].State.(type) {
		case harness.Done:
			return nil
		case harness.Faulted:
			return errors.New(s.Reason)
		}
		ran := false
		for i := len(tree) - 1; i >= 0; i-- {
			if _, ok := tree[i].State.(harness.Runnable); !ok {
				continue
			}
			err := ps.Runner.Run(ctx, tree[i].ID, time.Now().UTC())
			var held interface{ Leased() bool }
			if errors.As(err, &held) && held.Leased() {
				continue
			}
			if err != nil {
				return err
			}
			ran = true
			break
		}
		if !ran {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
}

// fail marks probe n failed with reason, as the person, unless the run
// already wrote where it ended.
func (ps *Probes) fail(ctx context.Context, b Book, name string, n int, reason string) {
	p, r, err := b.Probe(ctx, name, n)
	if err != nil || p.Status != Running {
		return
	}
	p.Status, p.Reason = Failed, reason
	body, err := json.Marshal(p.Probe)
	if err != nil {
		return
	}
	if _, err := b.commit(ctx, time.Now().UTC(), harness.Transition{Writes: []harness.Write{{ID: r.ID, Kind: ProbeKind, Body: body}}, Reads: []harness.RecordVersion{r.Exact()}}); err != nil {
		slog.Warn("mark probe failed", "probe", r.ID, "error", err)
	}
}
