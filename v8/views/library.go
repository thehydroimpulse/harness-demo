package views

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
)

// ErrNoView is the error for a name that serves no view.
var ErrNoView = errors.New("no view")

// Library finds the view a name serves and compiles each source once.
// "jobs@3" is the view that version 3 of program jobs exports: the "view"
// of its program/jobs@3 record. "jobs" is the version program/jobs names
// as shipped, as {"version": "3"}, and else the view embedded in this package.
type Library struct {
	Journal harness.Journal
	// Embedded are the TSX sources of the views in this package, by name.
	Embedded map[string]string

	mu       sync.Mutex
	compiled map[string]string // by name and source
}

// ProgramFiles is the body of a program/<name>@<version> record: the
// program's TypeScript and the view it exports, when it has one.
type ProgramFiles struct {
	Source string `json:"source,omitempty"`
	View   string `json:"view,omitempty"`
}

// Shipped is the body of a program/<name> record: the version people see.
type Shipped struct {
	Version string `json:"version"`
}

// Source returns the TSX that name serves, and the program version it comes
// from, which is empty for a view embedded in this package.
func (l *Library) Source(ctx context.Context, name string) (compose.Source, error) {
	program, version, pinned := strings.Cut(name, "@")
	if !pinned {
		var shipped Shipped
		found, err := l.read(ctx, harness.RecordID("program/"+program), &shipped)
		if err != nil {
			return compose.Source{}, err
		}
		if !found || shipped.Version == "" {
			if view, ok := l.Embedded[program]; ok {
				return compose.Source{Text: view}, nil
			}
			return compose.Source{}, fmt.Errorf("%w %s", ErrNoView, program)
		}
		version = shipped.Version
	}
	// The id v8.ProgramID gives a program version.
	id := harness.RecordID("program/" + program + "@" + version)
	var files ProgramFiles
	found, err := l.read(ctx, id, &files)
	if err != nil {
		return compose.Source{}, err
	}
	if !found || files.View == "" {
		return compose.Source{}, fmt.Errorf("%w: %s exports none", ErrNoView, id)
	}
	return compose.Source{Version: version, Text: files.View}, nil
}

// Script returns the compiled view that name serves.
func (l *Library) Script(ctx context.Context, name string) (string, error) {
	source, err := l.Source(ctx, name)
	if err != nil {
		return "", err
	}
	program, _, _ := strings.Cut(name, "@")
	return l.compile(program, source.Text)
}

// compile compiles a view's TSX as Compile does, once for each source.
func (l *Library) compile(name, source string) (string, error) {
	key := name + "\x00" + source
	l.mu.Lock()
	defer l.mu.Unlock()
	if script, ok := l.compiled[key]; ok {
		return script, nil
	}
	script, err := Compile(name, source)
	if err != nil {
		return "", err
	}
	if l.compiled == nil {
		l.compiled = map[string]string{}
	}
	l.compiled[key] = script
	return script, nil
}

// read decodes the latest version of the shared record id into body, and
// returns whether there is one.
func (l *Library) read(ctx context.Context, id harness.RecordID, body any) (bool, error) {
	records, err := l.Journal.Records(ctx, harness.Query{ID: id})
	if err != nil {
		return false, err
	}
	for _, r := range records {
		if r.Owner == "" {
			return true, json.Unmarshal(r.Body, body)
		}
	}
	return false, nil
}
