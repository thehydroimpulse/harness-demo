// Package systems runs systems, TypeScript programs that return target
// weights at each session, through glud's backtest.
package systems

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tommie/v8go"

	"github.com/thehydroimpulse/harness-demo/glud"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
)

// System is a compiled system: a module whose default export takes a step
// and returns weights, and which exports the funds it reads as universe.
// See engine.ts for what a step offers.
type System struct {
	Name   string
	Script v8.Script
	// decideLine is the line of the default export in the source, which an
	// error in the weights it returns points at.
	decideLine int
}

// defaultExport finds the line a module's default export starts on.
var defaultExport = regexp.MustCompile(`(?m)^\s*export\s+default\b`)

// Compile compiles a system's TypeScript. A source that doesn't compile is
// a *glud.SystemError at the first error.
func Compile(name, source string) (System, error) {
	script, err := v8.CompileScript(name, source)
	var ce *v8.CompileError
	if errors.As(err, &ce) {
		return System{}, &glud.SystemError{Message: ce.Message, Line: ce.At.Line, Column: ce.At.Column}
	}
	if err != nil {
		return System{}, err
	}
	s := System{Name: name, Script: script}
	if loc := defaultExport.FindStringIndex(source); loc != nil {
		s.decideLine = strings.Count(source[:loc[0]], "\n") + 1
		if source[loc[0]] == '\n' {
			s.decideLine++
		}
	}
	return s, nil
}

// failure is err, from running the system at session (zero before the
// first), as a *glud.SystemError at the place in the source it was thrown
// from.
func (s System) failure(err error, session glud.Date) error {
	var se *glud.SystemError
	if errors.As(err, &se) {
		return se
	}
	e := &glud.SystemError{Message: err.Error(), Session: session}
	var js *v8go.JSError
	if errors.As(err, &js) {
		e.Message = js.Message
		if at, ok := s.Script.ThrownAt(js.StackTrace+"\n"+js.Location, s.Name+".js"); ok {
			e.Line, e.Column = at.Line, at.Column
		}
	}
	return e
}

// market is the closes a system reads, lined up as a symphony's, with the
// step's session read at its trade price where there is one.
type market struct {
	glud.SessionCloses
	at         int // the session a step runs at
	indicators glud.Indicators
}

// series is ticker's closes through lag sessions before the step.
func (m *market) series(t glud.Ticker, lag int) (glud.Series[glud.Float], error) {
	s, ok := m.Funds[t]
	if !ok {
		return nil, fmt.Errorf("%s is not in the system's universe", t)
	}
	end := m.at + 1 - lag
	if lag < 0 || end < 1 {
		return nil, fmt.Errorf("no close for %s %d sessions back", t, lag)
	}
	return s[:end], nil
}

// read is an indicator of ticker as of lag sessions before the step.
func (m *market) read(i glud.Indicator, t glud.Ticker, lag int) (float64, error) {
	s, err := m.series(t, lag)
	if err != nil {
		return 0, err
	}
	x, ok := m.indicators.Value(i, t, s)
	if !ok {
		return 0, fmt.Errorf("not enough history for %s of %s", i, t)
	}
	return float64(x), nil
}

// session is the date lag sessions before the step.
func (m *market) session(lag int) (string, error) {
	if lag < 0 || m.at < lag {
		return "", fmt.Errorf("no session %d back", lag)
	}
	return glud.NewYorkDate(m.Sessions[m.at-lag]).String(), nil
}

// tradePrices is each session's trade price by fund, by session index.
func (m *market) tradePrices(bars map[glud.Ticker][]glud.Bar) map[glud.Ticker]map[int]glud.Float {
	out := map[glud.Ticker]map[int]glud.Float{}
	for t, bs := range bars {
		if _, ok := m.Funds[t]; !ok {
			continue
		}
		out[t] = map[int]glud.Float{}
		for _, b := range bs {
			if i, found := slices.BinarySearchFunc(m.Sessions, b.StartAt, time.Time.Compare); found {
				out[t][i] = glud.Float(b.Close.Float64())
			}
		}
	}
	return out
}

// stepScript builds the steps a system runs at from the host's functions.
// A step reads relative to the session the system runs at, so there is one
// step per lag, made once. A read is kept by the session it reads through
// for the next keptSessions sessions, since a system reads the same ones
// again as it looks back, and so is what a decision holds at a past session
// and its return to the next (__return). A read through the step's own session sees the trade price, so
// those are kept only for the step.
const stepScript = `"use strict";
const keptSessions = 1000;
let __now = 0;
const __reads = new Map(); // session index to its reads
const __decisions = new Map(); // session index to what each decision holds there, and its return to the next
const __steps = [];
const __lags = new WeakMap(); // step to its lag
function __makeStep(lag) {
  let step = __steps[lag];
  if (step !== undefined) return step;
  const read = (fn) => (ticker, n) => {
    ticker = String(ticker);
    n = Number(n ?? 0);
    const session = __now - lag;
    let kept = __reads.get(session);
    if (kept === undefined) {
      kept = new Map();
      __reads.set(session, kept);
    }
    const key = fn + "|" + ticker + "|" + n;
    let x = kept.get(key);
    if (x === undefined) {
      x = __host(__read, key + "|" + lag);
      kept.set(key, x);
    }
    return x;
  };
  step = Object.freeze({
    get session() { return __host(__session, lag); },
    close: read("price"),
    sma: read("sma"),
    rsi: read("rsi"),
    cumulativeReturn: read("return"),
    maxDrawdown: read("drawdown"),
    averageReturn: read("avg return"),
    back: (n) => {
      n = Number(n);
      if (!Number.isInteger(n) || n < 0) throw new Error("back takes a whole number of sessions");
      return __makeStep(lag + n);
    },
  });
  __steps[lag] = step;
  __lags.set(step, lag);
  return step;
}
function __return(then, now, decide) {
  const lag = __lags.get(then);
  const nowLag = __lags.get(now);
  if (lag === undefined || nowLag === undefined || lag === 0) return __stepReturn(then, now, decide(then));
  const session = __now - lag;
  let kept = __decisions.get(session);
  if (kept === undefined) {
    kept = new Map();
    __decisions.set(session, kept);
  }
  let decision = kept.get(decide);
  if (decision === undefined) {
    decision = { held: decide(then), next: undefined };
    kept.set(decide, decision);
  }
  // A return to the step's own session reads its trade price, so it is not
  // kept.
  if (nowLag === 0) return __stepReturn(then, now, decision.held);
  if (decision.next === undefined) decision.next = __stepReturn(then, now, decision.held);
  return decision.next;
}
function __stepReturn(then, now, held) {
  let r = 0;
  for (const [ticker, w] of Object.entries(held)) {
    r += w * (now.close(ticker) / then.close(ticker) - 1);
  }
  return r;
}
// __host calls a host function. The host throws its errors as text, so
// this throws them again as Errors, with the stack of the system's call.
function __host(f, ...args) {
  try {
    return f(...args);
  } catch (e) {
    throw e instanceof Error ? e : new Error(String(e));
  }
}
const __step = __makeStep(0);
function __decide(at) {
  // The last step's own reads saw its trade price, not its close.
  __reads.delete(__now);
  __reads.delete(at - keptSessions);
  __decisions.delete(at - keptSessions);
  __now = at;
  return JSON.stringify(main(__step));
}
function __settings() { return JSON.stringify({ universe: program.universe ?? [], corridor: program.corridor ?? 0 }); }
`

// maxHeap is the most memory a system's isolate may hold. A system that
// needs more stops with an error.
const maxHeap = 256 << 20

// isolate is a system loaded in its own V8 isolate, with the step's reads
// bound to market.
type isolate struct {
	name   string
	iso    *v8go.Isolate
	vm     *v8go.Context
	market *market
	stop   func()
}

// load loads the system in a new isolate, which ctx's end terminates.
// close must be called on the same OS thread.
func (s System) load(ctx context.Context) (*isolate, error) {
	iso := v8go.NewIsolate(v8go.WithResourceConstraints(16<<20, maxHeap))
	i := &isolate{name: s.Name, iso: iso}
	// The isolate is disposed only once a TerminateExecution that already
	// started has returned.
	terminated := make(chan struct{})
	after := context.AfterFunc(ctx, func() {
		defer close(terminated)
		iso.TerminateExecution()
	})
	i.stop = func() {
		if !after() {
			<-terminated
		}
	}
	global := v8go.NewObjectTemplate(iso)
	host := func(name string, f func(args []*v8go.Value) (any, error)) error {
		return global.Set(name, v8go.NewFunctionTemplate(iso, func(info *v8go.FunctionCallbackInfo) *v8go.Value {
			x, err := f(info.Args())
			if err == nil {
				var v *v8go.Value
				if v, err = v8go.NewValue(iso, x); err == nil {
					return v
				}
			}
			msg, _ := v8go.NewValue(iso, err.Error())
			return iso.ThrowException(msg)
		}))
	}
	if err := errors.Join(
		// A read comes as one text, "fn|ticker|n|lag", since each
		// argument is a call across to V8.
		host("__read", func(args []*v8go.Value) (any, error) {
			parts := strings.Split(args[0].String(), "|")
			if len(args) != 1 || len(parts) != 4 {
				return nil, errors.New("a read takes a ticker and a count")
			}
			n, err1 := strconv.Atoi(parts[2])
			lag, err2 := strconv.Atoi(parts[3])
			if err1 != nil || err2 != nil {
				return nil, errors.New("a read takes a whole number of sessions")
			}
			return i.market.read(glud.Indicator{Fn: glud.IndicatorFn(parts[0]), Window: n}, glud.Ticker(parts[1]), lag)
		}),
		host("__session", func(args []*v8go.Value) (any, error) {
			return i.market.session(int(args[0].Integer()))
		}),
	); err != nil {
		i.close()
		return nil, err
	}
	i.vm = v8go.NewContext(iso, global)
	for _, part := range []struct{ name, script string }{{"deterministic.js", v8.Deterministic}, {s.Name + ".js", s.Script.Code}, {"step.js", stepScript}} {
		if _, err := i.vm.RunScript(part.script, part.name); err != nil {
			i.close()
			if part.name == s.Name+".js" {
				return nil, s.failure(err, glud.Date{})
			}
			return nil, fmt.Errorf("%s: %w", part.name, err)
		}
	}
	return i, nil
}

func (i *isolate) close() {
	i.stop()
	if i.vm != nil {
		i.vm.Close()
	}
	i.iso.Dispose()
}

// Settings returns the funds the system reads and its corridor.
func (s System) Settings(ctx context.Context) (glud.SystemSettings, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	i, err := s.load(ctx)
	if err != nil {
		return glud.SystemSettings{}, err
	}
	defer i.close()
	return i.settings()
}

// Targets runs the system at each session of daily, oldest first, on the
// funds' closes lined up as glud.NewSessionCloses lines them, and yields
// each target as the system decides it. A session's price in tradePrices
// stands in for its close while the system runs at that session. Sessions
// before every read succeeds are the warm-up and are left out. An error
// after the first target, or weights that are negative, name a fund
// outside the universe or sum past 1, end the run with a
// *glud.SystemError. Weights are rounded to a basis point.
func (s System) Targets(ctx context.Context, daily, tradePrices map[glud.Ticker][]glud.Bar) iter.Seq2[glud.Target, error] {
	return func(yield func(glud.Target, error) bool) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		i, err := s.load(ctx)
		if err != nil {
			yield(glud.Target{}, err)
			return
		}
		defer i.close()
		settings, err := i.settings()
		if err != nil {
			yield(glud.Target{}, err)
			return
		}
		closes, err := glud.NewSessionCloses(settings.Universe, daily)
		if err != nil {
			yield(glud.Target{}, fmt.Errorf("%s: %w", s.Name, err))
			return
		}
		m := &market{SessionCloses: closes}
		i.market = m
		swaps := m.tradePrices(tradePrices)
		decide, err := function(i.vm, "__decide")
		if err != nil {
			yield(glud.Target{}, err)
			return
		}
		universe := map[glud.Ticker]bool{}
		for _, t := range settings.Universe {
			universe[t] = true
		}
		started := false
		for m.at = range m.Sessions {
			session := glud.NewYorkDate(m.Sessions[m.at])
			closes := map[glud.Ticker]glud.Float{}
			for t, prices := range swaps {
				if p, ok := prices[m.at]; ok {
					closes[t] = m.Funds[t][m.at]
					m.Funds[t][m.at] = p
				}
			}
			at, err := v8go.NewValue(i.iso, int32(m.at))
			if err != nil {
				yield(glud.Target{}, err)
				return
			}
			out, err := decide.Call(i.vm.Global(), at)
			for t, c := range closes {
				m.Funds[t][m.at] = c
			}
			if err != nil {
				if !started && ctx.Err() == nil && !errors.Is(err, v8go.ErrHeapLimitReached) {
					continue
				}
				if ctx.Err() != nil {
					err = ctx.Err()
				}
				yield(glud.Target{}, s.failure(err, session))
				return
			}
			weights, err := parseWeights(out.String(), universe)
			if err != nil {
				yield(glud.Target{}, &glud.SystemError{Message: err.Error(), Session: session, Line: s.decideLine})
				return
			}
			started = true
			if !yield(glud.Target{Session: m.Sessions[m.at], Weights: weights}, nil) {
				return
			}
		}
	}
}

// settings reads the universe and corridor the loaded system exports.
func (i *isolate) settings() (glud.SystemSettings, error) {
	f, err := function(i.vm, "__settings")
	if err != nil {
		return glud.SystemSettings{}, err
	}
	out, err := f.Call(i.vm.Global())
	if err != nil {
		return glud.SystemSettings{}, err
	}
	var raw struct {
		Universe []glud.Ticker `json:"universe"`
		Corridor float64       `json:"corridor"`
	}
	if err := json.Unmarshal([]byte(out.String()), &raw); err != nil || len(raw.Universe) == 0 {
		return glud.SystemSettings{}, fmt.Errorf("%s must export its universe, the funds it reads", i.name)
	}
	if raw.Corridor < 0 || raw.Corridor >= 1 || math.IsNaN(raw.Corridor) {
		return glud.SystemSettings{}, fmt.Errorf("%s exports a corridor of %v, want a fraction from 0 to 1", i.name, raw.Corridor)
	}
	corridor := glud.MustDec(strconv.FormatFloat(raw.Corridor, 'f', 4, 64))
	return glud.SystemSettings{Universe: raw.Universe, Corridor: corridor}, nil
}

func function(vm *v8go.Context, name string) (*v8go.Function, error) {
	v, err := vm.Global().Get(name)
	if err != nil {
		return nil, err
	}
	return v.AsFunction()
}

// parseWeights reads a system's weights and rounds each to a basis point.
// Weights must not be negative, must name funds in universe, and must sum
// to 1 or less.
func parseWeights(text string, universe map[glud.Ticker]bool) (glud.Weights, error) {
	var raw map[glud.Ticker]float64
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, fmt.Errorf("weights must be an object of numbers, got %s", text)
	}
	weights := glud.Weights{}
	var sum float64
	total := glud.DecOf(0)
	for _, t := range slices.Sorted(maps.Keys(raw)) {
		w := raw[t]
		switch {
		case math.IsNaN(w) || math.IsInf(w, 0):
			return nil, fmt.Errorf("the weight for %s is %v", t, w)
		case w < 0:
			return nil, fmt.Errorf("the weight for %s is %v, less than 0", t, w)
		case w > 0 && !universe[t]:
			return nil, fmt.Errorf("the weights hold %s, which is not in the universe", t)
		}
		sum += w
		if d := glud.MustDec(strconv.FormatFloat(w, 'f', 4, 64)); d.Sign() != 0 {
			weights[t] = d
			total = total.Add(d)
		}
	}
	if sum > 1+1e-9 {
		return nil, fmt.Errorf("weights sum to %s, more than 1: %s", strconv.FormatFloat(sum, 'f', -1, 64), glud.Weights(weights))
	}
	// Weights that sum to 1 can round to a little more, such as three of
	// 0.33335. The excess comes off the largest weight.
	if excess := total.Sub(glud.DecOf(1)); excess.Sign() > 0 {
		largest := slices.MaxFunc(slices.Sorted(maps.Keys(weights)), func(a, b glud.Ticker) int { return weights[a].Cmp(weights[b]) })
		weights[largest] = weights[largest].Sub(excess)
	}
	return weights, nil
}
