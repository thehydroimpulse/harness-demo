// Package render draws a program's view headless in V8, as the page would
// draw it, with its reads answered by the host's tools.
package render

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime"

	"github.com/tommie/v8go"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// Runtime is the view runtime with no page, bundled from ui/src/view.
//
//go:embed runtime.js
var Runtime string

// Renderer draws views with Tools answering their reads.
type Renderer struct {
	Tools harness.Tools
}

// actions are glud's tools that change something. A view calls them only on a
// press, which a headless draw never makes, so a call to one is refused.
var actions = map[string]bool{"run_job": true}

// maxRounds is the most times a view may read again once its reads come
// back, as when one read waits on another.
const maxRounds = 8

// maxHeap is the most memory a view's isolate may hold.
const maxHeap = 128 << 20

// settle is how far the clock moves after each round, in milliseconds: long
// enough for React's work and short of any read a view repeats.
const settle = 50

// message is one message the view sends the page.
type message struct {
	Tree   []json.RawMessage `json:"tree"`
	Read   int               `json:"read"`
	Tool   string            `json:"tool"`
	Input  json.RawMessage   `json:"input"`
	Failed *string           `json:"failed"`
}

// reply is what the page sends back for a read.
type reply struct {
	Result int             `json:"result"`
	Value  json.RawMessage `json:"value,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Render draws the view source, with its reads made as person. A read the
// tools refuse comes back to the view as its error, as it would on a page.
func (r Renderer) Render(ctx context.Context, person harness.PersonID, name, source string) (views.Drawing, error) {
	script, err := views.CompileScript(name, source, "__harnessView")
	if err != nil {
		return views.Drawing{}, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	iso := v8go.NewIsolate(v8go.WithResourceConstraints(16<<20, maxHeap))
	defer iso.Dispose()
	stop := context.AfterFunc(ctx, iso.TerminateExecution)
	defer stop()
	vm := v8go.NewContext(iso)
	defer vm.Close()
	run := func(code, origin string) (*v8go.Value, error) {
		v, err := vm.RunScript(code, origin)
		vm.PerformMicrotaskCheckpoint()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return v, err
	}
	if _, err := run(Runtime, "runtime.js"); err != nil {
		return views.Drawing{}, fmt.Errorf("runtime.js: %w", err)
	}
	if _, err := run(script, name+".js"); err != nil {
		return views.Drawing{Failed: err.Error()}, nil
	}
	if _, err := run("__harnessStart(__harnessView)", "start.js"); err != nil {
		return views.Drawing{}, err
	}
	var drawing views.Drawing
	answered := map[string]reply{}
	for range maxRounds {
		// The timers due now, and then React's work they start.
		until := 0
		for {
			more, err := run(fmt.Sprintf("__harnessNext(performance.now() + %d)", until), "step.js")
			if err != nil {
				return views.Drawing{}, err
			}
			if !more.Boolean() {
				break
			}
			until = settle
		}
		if _, err := run(fmt.Sprintf("__harnessNext(performance.now() + %d)", settle), "step.js"); err != nil {
			return views.Drawing{}, err
		}
		taken, err := run("__harnessTake()", "take.js")
		if err != nil {
			return views.Drawing{}, err
		}
		var messages []message
		if err := json.Unmarshal([]byte(taken.String()), &messages); err != nil {
			return views.Drawing{}, err
		}
		var replies []reply
		for _, m := range messages {
			switch {
			case m.Failed != nil:
				return views.Drawing{Failed: *m.Failed}, nil
			case m.Tree != nil:
				drawing.Tree = m.Tree
			case m.Read > 0:
				key := m.Tool + "\x00" + string(m.Input)
				rep, ok := answered[key]
				if !ok {
					if rep, err = r.read(ctx, person, m.Tool, m.Input); err != nil {
						return views.Drawing{}, err
					}
					answered[key] = rep
				}
				rep.Result = m.Read
				replies = append(replies, rep)
			}
		}
		if len(replies) == 0 {
			break
		}
		for _, rep := range replies {
			raw, _ := json.Marshal(rep)
			if _, err := run(fmt.Sprintf("__harnessDeliver(%q)", raw), "deliver.js"); err != nil {
				return views.Drawing{}, err
			}
		}
	}
	return drawing, nil
}

// read calls tool as person. A refusal is the reply's error, as a page
// shows the view one.
func (r Renderer) read(ctx context.Context, person harness.PersonID, tool string, input json.RawMessage) (reply, error) {
	if actions[tool] {
		return reply{Error: tool + " changes something, and a check only reads"}, nil
	}
	if len(input) == 0 || string(input) == "null" {
		input = json.RawMessage(`{}`)
	}
	result, err := r.Tools.Call(ctx, harness.ToolCall{Name: tool, Input: input, Owner: person})
	if err != nil {
		return reply{}, err
	}
	if result.Failed != "" {
		return reply{Error: result.Failed}, nil
	}
	return reply{Value: result.Output}, nil
}
