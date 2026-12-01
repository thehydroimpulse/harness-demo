package views

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
)

// Shelf is where drafts of program views go live: program/<name>@<k> holds
// each version shipped and program/<name> names the one people see. A draft
// is checked by drawing it and the live view with Renderer, which, when nil,
// passes every draft that compiles.
type Shelf struct {
	Journal  harness.Journal
	Library  *Library
	Renderer Renderer
}

// Live returns the view name serves, the same for every person.
func (s Shelf) Live(ctx context.Context, _ harness.PersonID, name string) (compose.Source, error) {
	live, err := s.Library.Source(ctx, name)
	if err != nil {
		return compose.Source{}, fmt.Errorf("%w: %v", compose.ErrNotFound, err)
	}
	return live, nil
}

// Compile returns why source does not compile, or nil.
func (Shelf) Compile(name, source string) error {
	_, err := Compile(name, source)
	return err
}

// Script compiles source for the page.
func (Shelf) Script(name, source string) (string, error) { return Compile(name, source) }

// Check draws source and the live view, both reading glud as person.
func (s Shelf) Check(ctx context.Context, person harness.PersonID, name, source string) (compose.Check, error) {
	if s.Renderer == nil {
		return compose.Check{}, nil
	}
	live, err := s.Live(ctx, person, name)
	if err != nil {
		return compose.Check{}, err
	}
	drawn, err := s.Renderer.Render(ctx, person, name, source)
	if err != nil {
		return compose.Check{}, err
	}
	shown, err := s.Renderer.Render(ctx, person, name, live.Text)
	if err != nil {
		return compose.Check{}, err
	}
	return NewCheck(drawn, shown), nil
}

// Ship keeps source as program/<name>@<k>, with k one past the highest
// version kept, and names k in program/<name>, as person at now.
func (s Shelf) Ship(ctx context.Context, person harness.PersonID, name, source string, now time.Time) (string, error) {
	kept, err := s.Journal.Records(ctx, harness.Query{Prefix: "program/" + name + "@"})
	if err != nil {
		return "", err
	}
	k := 0
	for _, r := range kept {
		_, v, _ := strings.Cut(string(r.ID), "@")
		if x, err := strconv.Atoi(v); err == nil && x > k && r.Owner == "" {
			k = x
		}
	}
	version := strconv.Itoa(k + 1)
	files, _ := json.Marshal(ProgramFiles{View: source})
	shipped, _ := json.Marshal(Shipped{Version: version})
	id := harness.RecordID("program/" + name + "@" + version)
	p := harness.Person{ID: person, Journal: s.Journal}
	_, err = p.Commit(ctx, now, harness.Transition{
		Writes: []harness.Write{{ID: id, Kind: "program", Body: files}, {ID: harness.RecordID("program/" + name), Kind: "program", Body: shipped}},
		Reads:  []harness.RecordVersion{{ID: id}},
	})
	return version, err
}
