// Package v8 runs JavaScript programs in V8 isolates, one per attempt.
package v8

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tommie/v8go"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/market"
)

//go:embed prelude.js
var prelude string

// Deterministic is the script that makes the clock and randomness fail. It
// runs before every program and system.
//
//go:embed deterministic.js
var Deterministic string

// Engine runs each program from its source: a script that defines
// main(input, host), which may be async, as Compile makes it. See prelude.js
// for host and sdk.ts for the module programs reach it through. A program
// it isn't built with is a `program` record that a scope wrote, so a model
// can write programs, such as how it recalls, and later scopes run them.
type Engine struct {
	Programs map[harness.Program]string
}

// ProgramID is the id of the record that holds program p's TypeScript, as
// {"source": "..."}. Write each version once: a scope that reruns reads the
// source again, and other source makes it diverge.
func ProgramID(p harness.Program) harness.RecordID {
	return harness.RecordID("program/" + p.Name + "@" + p.Version)
}

func (e Engine) Run(ctx context.Context, p harness.Program, input json.RawMessage, run *harness.Run) (json.RawMessage, error) {
	source, ok := e.Programs[p]
	if !ok {
		var err error
		if source, err = written(ctx, p, run); err != nil {
			return nil, err
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	iso := v8go.NewIsolate()
	defer iso.Dispose()
	// A cancel stops the script. The isolate is disposed only once a
	// TerminateExecution that already started has returned.
	terminated := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(terminated)
		iso.TerminateExecution()
	})
	defer func() {
		if !stop() {
			<-terminated
		}
	}()

	// broken holds a failure of the host itself, which no program can catch.
	var broken error
	global := v8go.NewObjectTemplate(iso)
	if err := global.Set("__host", v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
		args := info.Args()
		if len(args) != 2 {
			broken = fmt.Errorf("__host takes 2 arguments, got %d", len(args))
			iso.TerminateExecution()
			return nil
		}
		reply, err := json.Marshal(call(ctx, run, args[0].String(), []byte(args[1].String())))
		if err != nil {
			broken = err
			iso.TerminateExecution()
			return nil
		}
		v, err := v8go.NewValue(iso, string(reply))
		if err != nil {
			broken = err
			iso.TerminateExecution()
			return nil
		}
		return v
	})); err != nil {
		return nil, err
	}
	vm := v8go.NewContext(iso, global)
	defer vm.Close()
	if _, err := vm.RunScript(Deterministic, "deterministic.js"); err != nil {
		return nil, err
	}
	if _, err := vm.RunScript(prelude, "prelude.js"); err != nil {
		return nil, err
	}
	if _, err := vm.RunScript(source, p.Name+".js"); err != nil {
		return nil, err
	}
	main, err := vm.Global().Get("__run")
	if err != nil {
		return nil, err
	}
	fn, err := main.AsFunction()
	if err != nil {
		return nil, err
	}
	arg, err := v8go.NewValue(iso, string(input))
	if err != nil {
		return nil, err
	}
	out, err := fn.Call(vm.Global(), arg)
	if err == nil {
		out, err = settle(vm, out)
	}
	if broken != nil {
		return nil, broken
	}
	if err != nil {
		return nil, err
	}
	result, err := v8go.JSONStringify(vm, out)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(result), nil
}

// written is program p compiled from its record.
func written(ctx context.Context, p harness.Program, run *harness.Run) (string, error) {
	records, err := run.Query(ctx, harness.Query{ID: ProgramID(p), Kind: "program"})
	if err != nil {
		return "", err
	}
	if len(records) == 0 {
		return "", fmt.Errorf("no program %s@%s", p.Name, p.Version)
	}
	var body struct {
		Source string `json:"source"`
	}
	if err := json.Unmarshal(records[0].Body, &body); err != nil {
		return "", fmt.Errorf("program %s@%s: %w", p.Name, p.Version, err)
	}
	return Compile(p.Name, body.Source)
}

// Compile turns a program's TypeScript into a script that defines main, as
// the engine runs it: the module's default export, or the main it exports.
// esbuild strips the types and bundles @harness/sdk (sdk.ts), @harness/engine
// (engine.ts) and @harness/notices (notices.ts), the modules a program or
// system may import. A source that doesn't compile is a *CompileError.
func Compile(name, source string) (string, error) {
	script, err := CompileScript(name, source)
	return script.Code, err
}

// Script is a program compiled as Compile compiles it, with the map from
// the script's lines back to the program's TypeScript.
type Script struct {
	Code      string
	sourceMap sourceMap
}

// CompileScript compiles as Compile does and keeps the source map.
func CompileScript(name, source string) (Script, error) {
	out := api.Build(api.BuildOptions{
		Stdin:       &api.StdinOptions{Contents: source, Loader: api.LoaderTS, Sourcefile: name + ".ts"},
		Bundle:      true,
		Format:      api.FormatIIFE,
		GlobalName:  "program",
		Target:      api.ES2022,
		Write:       false,
		Outfile:     name + ".js",
		Sourcemap:   api.SourceMapExternal,
		Plugins:     []api.Plugin{sdkPlugin},
		LogLevel:    api.LogLevelSilent,
		TreeShaking: api.TreeShakingTrue,
	})
	if len(out.Errors) > 0 {
		e := &CompileError{Name: name}
		var texts []string
		for _, m := range out.Errors {
			texts = append(texts, m.Text)
			if m.Location != nil && e.At.Line == 0 && m.Location.File == name+".ts" {
				e.At = Position{Line: m.Location.Line, Column: m.Location.Column + 1}
			}
		}
		e.Message = strings.Join(texts, "; ")
		return Script{}, e
	}
	var script Script
	for _, f := range out.OutputFiles {
		if strings.HasSuffix(f.Path, ".map") {
			script.sourceMap = parseSourceMap(f.Contents, name+".ts")
		} else {
			script.Code = string(f.Contents) + "var main = program.default ?? program.main;\n"
		}
	}
	return script, nil
}

// CompileError is a program's TypeScript that doesn't compile: why, and
// where the first error is when esbuild places it.
type CompileError struct {
	Name    string
	Message string
	At      Position
}

func (e *CompileError) Error() string { return e.Name + ".ts: " + e.Message }

//go:embed sdk.ts
var sdk string

// EngineModule is the TypeScript of @harness/engine, which systems import.
//
//go:embed engine.ts
var EngineModule string

//go:embed notices.ts
var noticesModule string

// modules are the packages a program or system may import, by name.
var modules = map[string]*string{"@harness/sdk": &sdk, "@harness/engine": &EngineModule, "@harness/notices": &noticesModule, "@harness/market": &market.Module}

// sdkPlugin resolves @harness/sdk to sdk.ts, @harness/engine to engine.ts,
// @harness/notices to notices.ts and @harness/market to market/market.ts.
var sdkPlugin = api.Plugin{
	Name: "harness-modules",
	Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: `^@harness/(sdk|engine|notices|market)$`}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
			return api.OnResolveResult{Path: args.Path, Namespace: "harness"}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: `.*`, Namespace: "harness"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
			return api.OnLoadResult{Contents: modules[args.Path], Loader: api.LoaderTS}, nil
		})
	},
}

// settle returns what an async main resolved to. Host calls are synchronous,
// so one microtask checkpoint runs the program to its end.
func settle(vm *v8go.Context, out *v8go.Value) (*v8go.Value, error) {
	if !out.IsPromise() {
		return out, nil
	}
	promise, err := out.AsPromise()
	if err != nil {
		return nil, err
	}
	vm.PerformMicrotaskCheckpoint()
	switch promise.State() {
	case v8go.Fulfilled:
		return promise.Result(), nil
	case v8go.Rejected:
		return nil, errors.New(promise.Result().DetailString())
	default:
		return nil, errors.New("main is waiting on a promise the host never settles")
	}
}

// reply is what a host call returns to the program: a value, or an error,
// marked stale when a commit was refused for a stale read, reserved when it
// wrote what only a person writes, or failed when a tool answered with a
// failure or a child faulted.
type reply struct {
	Value    any    `json:"value,omitempty"`
	Error    string `json:"error,omitempty"`
	Stale    bool   `json:"stale,omitempty"`
	Reserved bool   `json:"reserved,omitempty"`
	Failed   bool   `json:"failed,omitempty"`
}

// The requests of host calls that take more than one value.
type (
	onceCall struct {
		Key        string             `json:"key"`
		Transition harness.Transition `json:"transition"`
	}
	joinCall struct {
		Child harness.ScopeID `json:"child"`
	}
	resumeCall struct {
		Target harness.ScopeID `json:"target"`
		Resume harness.Resume  `json:"resume"`
	}
)

// decodeStrict decodes request into v and refuses a field v does not have,
// so a commit with refs inside a write fails rather than drops the refs.
func decodeStrict(request []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(request))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func call(ctx context.Context, run *harness.Run, kind string, request []byte) reply {
	value, err := dispatch(ctx, run, kind, request)
	if err == nil {
		return reply{Value: value}
	}
	var refused interface{ Stale() bool }
	var personOnly interface{ Reserved() bool }
	var failed interface{ Failed() bool }
	return reply{
		Error:    err.Error(),
		Stale:    errors.As(err, &refused) && refused.Stale(),
		Reserved: errors.As(err, &personOnly) && personOnly.Reserved(),
		Failed:   errors.As(err, &failed) && failed.Failed(),
	}
}

func dispatch(ctx context.Context, run *harness.Run, kind string, request []byte) (any, error) {
	switch kind {
	case "now":
		return run.Now(ctx)
	case "query":
		var q harness.Query
		if err := json.Unmarshal(request, &q); err != nil {
			return nil, fmt.Errorf("query: %w", err)
		}
		return run.Query(ctx, q)
	case "commit":
		var t harness.Transition
		if err := decodeStrict(request, &t); err != nil {
			return nil, fmt.Errorf("commit: %w. A commit is { writes: [{ id, kind, body }], refs: [{ from, to: { id, version }, label }], reads: [{ id, version }] }", err)
		}
		return run.Commit(ctx, t)
	case "commitOnce":
		var c onceCall
		if err := decodeStrict(request, &c); err != nil {
			return nil, fmt.Errorf("commitOnce: %w. A commit is { writes: [{ id, kind, body }], refs: [{ from, to: { id, version }, label }], reads: [{ id, version }] }", err)
		}
		return run.CommitOnce(ctx, c.Key, c.Transition)
	case "dialog":
		var p harness.Prompt
		if err := json.Unmarshal(request, &p); err != nil {
			return nil, fmt.Errorf("dialog: %w", err)
		}
		return run.Dialog(ctx, p)
	case "tool":
		var c harness.ToolCall
		if err := json.Unmarshal(request, &c); err != nil {
			return nil, fmt.Errorf("tool: %w", err)
		}
		return run.Tool(ctx, c)
	case "spawn":
		var c harness.Child
		if err := json.Unmarshal(request, &c); err != nil {
			return nil, fmt.Errorf("spawn: %w", err)
		}
		return run.Spawn(ctx, c)
	case "join":
		var j joinCall
		if err := json.Unmarshal(request, &j); err != nil {
			return nil, fmt.Errorf("join: %w", err)
		}
		return run.Join(ctx, j.Child)
	case "subscribe":
		var sub harness.Subscription
		if err := json.Unmarshal(request, &sub); err != nil {
			return nil, fmt.Errorf("subscribe: %w", err)
		}
		return run.Subscribe(ctx, sub)
	case "park":
		return run.Park(ctx)
	case "scope":
		s := run.Scope()
		return map[string]harness.ScopeID{"id": s.ID, "parent": s.Parent}, nil
	case "resume":
		var r resumeCall
		if err := json.Unmarshal(request, &r); err != nil {
			return nil, fmt.Errorf("resume: %w", err)
		}
		return nil, run.Resume(ctx, r.Target, r.Resume)
	}
	return nil, fmt.Errorf("no host call %q", kind)
}
