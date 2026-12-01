// Package host serves the harness's evals over HTTP for glud.app: each suite
// with its kept report, the live runs kept as records, and runs started from
// the app, with each case's run streamed as it goes.
package host

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	harnesshttp "github.com/thehydroimpulse/harness-demo/harness/http"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// PersonHeader names the person a request acts for. glud sets it on each
// request it forwards, and only glud reaches the host.
const PersonHeader = "Harness-Person"

// maxRuns is how many runs started here the host holds in memory, with
// their journals.
const maxRuns = 12

// Mode is how a report came to be.
type Mode string

const (
	// KeptMode is a suite's kept report, which a change must match.
	KeptMode Mode = "kept"
	// ReplayMode runs a suite on its held replies, which costs nothing.
	ReplayMode Mode = "replay"
	// LiveMode runs a suite with the live model. Its report is kept as a
	// record.
	LiveMode Mode = "live"
)

// Entry is a report with how it came to be. While its run goes, Results
// holds every case, and Waiting the cases not graded yet.
type Entry struct {
	evals.Report
	Mode      Mode     `json:"mode"`
	IsRunning bool     `json:"running"`
	Waiting   []string `json:"waiting,omitempty"`
	// HasRuns is set when the host holds the run of each case, which a
	// report kept as a record does not.
	HasRuns bool `json:"hasRuns,omitempty"`
	// Reason is why the run ended without a report.
	Reason string `json:"reason,omitempty"`
	// Verdict is the report next to the suite's kept one.
	Verdict *evals.Verdict `json:"verdict,omitempty"`
}

// Summary is a suite with its kept report, without results.
type Summary struct {
	Name       string `json:"name"`
	Cases      int    `json:"cases"`
	KeptReport *Entry `json:"kept,omitempty"`
}

// Index is every suite, and every report newest first, without results.
type Index struct {
	Suites  []Summary `json:"suites"`
	Reports []Entry   `json:"reports"`
}

// Evals runs the suites and serves their reports:
//
//	GET  /evals                               the Index
//	POST /evals/{suite}?mode=replay|live      starts a run and returns its Entry
//	GET  /evals/{suite}/{id}                  one Entry with its results
//	GET  /evals/{suite}/{id}/runs/{scope...}  one case's run, as harnesshttp.Runs
//
// The id of a suite's kept report is "kept".
type Evals struct {
	Suites []string
	// Live is the model of live runs. Without one, a run only replays.
	Live harness.Model
	// MaxCost is the most one live run spends.
	MaxCost harness.Micro
	// Reports keeps the report of each live run as a record.
	Reports harness.Journal

	mu   sync.Mutex
	runs []*evalRun
}

// evalRun is a run started here: its entry, and the journals and hub of its
// cases.
type evalRun struct {
	entry Entry
	// person started the run. Only they see a run of the market suite.
	person   harness.PersonID
	journals *journals
	hub      *harness.Hub
}

// Handler serves e on a mux of its own.
func (e *Evals) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /evals", e.serveIndex)
	mux.HandleFunc("POST /evals/{suite}", e.serveStart)
	mux.HandleFunc("GET /evals/{suite}/{id}", e.serveEntry)
	mux.HandleFunc("GET /evals/{suite}/{id}/runs/{scope...}", e.serveRun)
	return mux
}

func (e *Evals) serveIndex(w http.ResponseWriter, r *http.Request) {
	index, err := e.Index(r.Context(), harness.PersonID(r.Header.Get(PersonHeader)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, index)
}

func (e *Evals) serveStart(w http.ResponseWriter, r *http.Request) {
	person := harness.PersonID(r.Header.Get(PersonHeader))
	if person == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	entry, err := e.Start(context.WithoutCancel(r.Context()), r.PathValue("suite"), Mode(cmp.Or(r.URL.Query().Get("mode"), string(ReplayMode))), person)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusAccepted, entry)
}

func (e *Evals) serveEntry(w http.ResponseWriter, r *http.Request) {
	entry, ok, err := e.Entry(r.Context(), r.PathValue("suite"), r.PathValue("id"), harness.PersonID(r.Header.Get(PersonHeader)))
	switch {
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	case !ok:
		http.NotFound(w, r)
	default:
		writeJSON(w, http.StatusOK, entry)
	}
}

// serveRun streams one case's run of a run started here. The reports kept
// as records have no journals: a replay of the suite shows its runs.
func (e *Evals) serveRun(w http.ResponseWriter, r *http.Request) {
	run := e.run(r.PathValue("suite"), r.PathValue("id"))
	if run == nil || !run.isSeenBy(harness.PersonID(r.Header.Get(PersonHeader))) {
		http.NotFound(w, r)
		return
	}
	r.SetPathValue("id", r.PathValue("scope"))
	harnesshttp.Runs{Trees: run.journals, Hub: run.hub}.ServeHTTP(w, r)
}

// Index reads every suite with its kept report, and the reports of the runs
// started here and of the live runs kept as records, as person sees them.
func (e *Evals) Index(ctx context.Context, person harness.PersonID) (Index, error) {
	index := Index{Suites: []Summary{}, Reports: []Entry{}}
	for _, name := range e.Suites {
		suite, err := e.suite(ctx, name, person)
		if err != nil {
			return Index{}, err
		}
		summary := Summary{Name: name, Cases: len(suite.Cases)}
		if kept, ok, err := e.keptEntry(ctx, name, person); err != nil {
			return Index{}, err
		} else if ok {
			summary.KeptReport = kept.withoutResults()
		}
		index.Suites = append(index.Suites, summary)
	}
	seen := map[harness.RecordID]bool{}
	e.mu.Lock()
	for _, run := range e.runs {
		if !run.isSeenBy(person) {
			continue
		}
		index.Reports = append(index.Reports, *run.entry.withoutResults())
		seen[run.entry.RecordID()] = true
	}
	e.mu.Unlock()
	records, err := e.Reports.Records(ctx, harness.Query{Kind: evals.ReportKind, Owner: person})
	if err != nil {
		return Index{}, err
	}
	for _, rec := range records {
		if seen[rec.ID] {
			continue
		}
		entry, err := recordEntry(rec)
		if err != nil {
			return Index{}, err
		}
		index.Reports = append(index.Reports, *entry.withoutResults())
	}
	slices.SortFunc(index.Reports, func(a, b Entry) int { return b.StartedAt.Compare(a.StartedAt) })
	return index, nil
}

// Entry reads the report id of suite: the kept one, a run started here or a
// live run kept as a record, as person sees them.
func (e *Evals) Entry(ctx context.Context, suite, id string, person harness.PersonID) (Entry, bool, error) {
	if id == string(KeptMode) {
		if !slices.Contains(e.Suites, suite) {
			return Entry{}, false, nil
		}
		entry, ok, err := e.keptEntry(ctx, suite, person)
		if err != nil || ok {
			return entry, ok, err
		}
		// A suite with nothing kept yet, such as a person's market suite
		// before their first live run, has an empty kept report.
		return Entry{Report: evals.Report{ID: string(KeptMode), Suite: suite}, Mode: KeptMode}, true, nil
	}
	if run := e.run(suite, id); run != nil && run.isSeenBy(person) {
		e.mu.Lock()
		defer e.mu.Unlock()
		entry := run.entry
		entry.Results = slices.Clone(entry.Results)
		entry.Waiting = slices.Clone(entry.Waiting)
		return entry, true, nil
	}
	records, err := e.Reports.Records(ctx, harness.Query{ID: evals.Report{Suite: suite, ID: id}.RecordID(), Owner: person})
	if err != nil || len(records) == 0 {
		return Entry{}, false, err
	}
	entry, err := recordEntry(records[0])
	return entry, err == nil, err
}

// Start runs suite in mode for person, and returns its entry as it starts.
// Only one live run goes at a time. A live run's report is kept as a record
// that person writes.
func (e *Evals) Start(ctx context.Context, name string, mode Mode, person harness.PersonID) (Entry, error) {
	if !slices.Contains(e.Suites, name) {
		return Entry{}, fmt.Errorf("no suite %s", name)
	}
	suite, err := e.suite(ctx, name, person)
	if err != nil {
		return Entry{}, err
	}
	if len(suite.Cases) == 0 {
		return Entry{}, fmt.Errorf("suite %s has no cases", name)
	}
	var model harness.Model
	switch mode {
	case ReplayMode:
		if name == suites.MarketName {
			return Entry{}, errors.New("the market suite runs live only: it holds no replies")
		}
		if model, err = suites.HeldReplies(name, nil); err != nil {
			return Entry{}, err
		}
	case LiveMode:
		if e.Live == nil {
			return Entry{}, errors.New("no live model")
		}
		model = &Budget{Model: e.Live, Max: e.MaxCost}
	default:
		return Entry{}, fmt.Errorf("no mode %s", mode)
	}
	runner, err := suites.Runner(model)
	if err != nil {
		return Entry{}, err
	}
	now := time.Now().UTC()
	run := &evalRun{journals: &journals{}, hub: &harness.Hub{}, person: person}
	run.entry = Entry{
		Report:    evals.Report{ID: now.Format("20060102T150405Z") + "-" + string(mode), Suite: name, StartedAt: now, Results: make([]evals.Result, len(suite.Cases))},
		Mode:      mode,
		IsRunning: true,
		HasRuns:   true,
	}
	for i, c := range suite.Cases {
		run.entry.Results[i] = evals.Result{Case: c.ID, Split: c.Split, Scope: c.Scope(name)}
		run.entry.Waiting = append(run.entry.Waiting, c.ID)
	}
	if err := e.add(run); err != nil {
		return Entry{}, err
	}
	runner.Journal = run.journals.New
	runner.Stream = run.hub
	runner.Results = func(res evals.Result) { e.grade(run, res) }
	go e.finish(ctx, run, runner, suite, person)
	entry, _, err := e.Entry(ctx, name, run.entry.ID, person)
	return entry, err
}

// suite is the suite called name. The market suite is person's: the cases
// they kept from their market goal's runs, on their goal as it stands.
func (e *Evals) suite(ctx context.Context, name string, person harness.PersonID) (evals.Suite, error) {
	if name != suites.MarketName {
		return suites.Named(name)
	}
	if person == "" {
		return suites.Market(nil, harness.Record{}), nil
	}
	records, err := e.Reports.Records(ctx, harness.Query{Prefix: "case/market/" + string(person) + "/", Kind: CaseKind, Owner: person})
	if err != nil {
		return evals.Suite{}, err
	}
	var cases []evals.Case
	for _, rec := range records {
		if rec.Owner != person {
			continue
		}
		var c evals.Case
		if err := json.Unmarshal(rec.Body, &c); err != nil {
			return evals.Suite{}, fmt.Errorf("%s: %w", rec.ID, err)
		}
		cases = append(cases, c)
	}
	goal, err := e.Reports.Records(ctx, harness.Query{ID: goals.Member{User: string(person)}.GoalID(), Owner: person})
	if err != nil {
		return evals.Suite{}, err
	}
	if len(goal) == 0 {
		return suites.Market(nil, harness.Record{}), nil
	}
	return suites.Market(cases, goal[0]), nil
}

// isSeenBy reports whether person sees run: every run, except a run of the
// market suite, which only the person who started it sees.
func (run *evalRun) isSeenBy(person harness.PersonID) bool {
	return run.entry.Suite != suites.MarketName || run.person == person
}

// add holds run, and drops the oldest runs that ended past maxRuns.
func (e *Evals) add(run *evalRun) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, other := range e.runs {
		if other.entry.RecordID() == run.entry.RecordID() {
			return fmt.Errorf("%s already runs", run.entry.ID)
		}
		if run.entry.Mode == LiveMode && other.entry.Mode == LiveMode && other.entry.IsRunning {
			return fmt.Errorf("live run %s still runs", other.entry.ID)
		}
	}
	e.runs = append(e.runs, run)
	for len(e.runs) > maxRuns {
		i := slices.IndexFunc(e.runs, func(r *evalRun) bool { return !r.entry.IsRunning })
		if i < 0 {
			break
		}
		e.runs = slices.Delete(e.runs, i, i+1)
	}
	return nil
}

// grade sets a case's result in run as soon as it is graded.
func (e *Evals) grade(run *evalRun, res evals.Result) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if i := slices.IndexFunc(run.entry.Results, func(r evals.Result) bool { return r.Case == res.Case }); i >= 0 {
		run.entry.Results[i] = res
	}
	run.entry.Waiting = slices.DeleteFunc(run.entry.Waiting, func(c string) bool { return c == res.Case })
}

// finish runs run's suite to the end, sets its report, and keeps the report
// of a live run as a record.
func (e *Evals) finish(ctx context.Context, run *evalRun, runner evals.Runner, suite evals.Suite, person harness.PersonID) {
	report, err := runner.Run(ctx, run.entry.ID, suite, suites.Params())
	if err == nil {
		report.StartedAt = run.entry.StartedAt
	}
	kept, hasKept, keptErr := e.keptReport(ctx, suite.Name, person)
	e.mu.Lock()
	run.entry.IsRunning = false
	run.entry.Waiting = nil
	if err != nil {
		run.entry.Reason = err.Error()
	} else {
		run.entry.Report = report
		if hasKept && keptErr == nil {
			v := evals.Gate{}.Compare(kept, report)
			run.entry.Verdict = &v
		}
	}
	mode := run.entry.Mode
	e.mu.Unlock()
	if err != nil || mode != LiveMode {
		return
	}
	write, err := report.Write()
	if err == nil {
		t := harness.Transition{Writes: []harness.Write{write}}
		if suite.Name == suites.MarketName {
			t.Owner = person
		}
		_, err = harness.Person{ID: person, Journal: e.Reports}.Commit(ctx, time.Now().UTC(), t)
	}
	if err != nil {
		slog.Error("keep eval report", "suite", suite.Name, "report", report.ID, "error", err)
	}
}

// keptReport is the report a run of suite must match: the suite's kept one,
// or for the market suite, person's last live report of it.
func (e *Evals) keptReport(ctx context.Context, suite string, person harness.PersonID) (evals.Report, bool, error) {
	if suite != suites.MarketName {
		return suites.KeptReport(suite)
	}
	records, err := e.Reports.Records(ctx, harness.Query{Prefix: "report/" + suite + "/", Kind: evals.ReportKind, Owner: person})
	if err != nil {
		return evals.Report{}, false, err
	}
	var last evals.Report
	for _, rec := range records {
		var r evals.Report
		if rec.Owner != person || json.Unmarshal(rec.Body, &r) != nil {
			continue
		}
		if r.StartedAt.After(last.StartedAt) {
			last = r
		}
	}
	return last, !last.StartedAt.IsZero(), nil
}

// run returns the run started here as report id of suite, or nil.
func (e *Evals) run(suite, id string) *evalRun {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, run := range e.runs {
		if run.entry.Suite == suite && run.entry.ID == id {
			return run
		}
	}
	return nil
}

// keptEntry is the kept report of suite as person sees it, as an entry.
func (e *Evals) keptEntry(ctx context.Context, suite string, person harness.PersonID) (Entry, bool, error) {
	kept, ok, err := e.keptReport(ctx, suite, person)
	if err != nil || !ok {
		return Entry{}, ok, err
	}
	return Entry{Report: kept, Mode: KeptMode}, true, nil
}

// recordEntry is the live run's report kept as rec, with its verdict next
// to the suite's kept report.
func recordEntry(rec harness.Record) (Entry, error) {
	var report evals.Report
	if err := json.Unmarshal(rec.Body, &report); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", rec.ID, err)
	}
	entry := Entry{Report: report, Mode: LiveMode}
	kept, ok, err := suites.KeptReport(report.Suite)
	if err != nil {
		return Entry{}, err
	}
	if ok {
		v := evals.Gate{}.Compare(kept, report)
		entry.Verdict = &v
	}
	return entry, nil
}

// withoutResults is a copy of e without its results, as a list shows it.
func (e Entry) withoutResults() *Entry {
	e.Results = nil
	e.Waiting = nil
	return &e
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// journals holds the journals of one run's cases, each case on a journal of
// its own, and reads a case's run from whichever holds it.
type journals struct {
	mu  sync.Mutex
	all []*local.Journal
}

// New returns an empty journal for the next case.
func (js *journals) New() harness.Journal {
	js.mu.Lock()
	defer js.mu.Unlock()
	j := &local.Journal{}
	js.all = append(js.all, j)
	return j
}

func (js *journals) Tree(ctx context.Context, root harness.ScopeID) ([]harness.Scope, error) {
	j, err := js.holding(ctx, root)
	if err != nil {
		return nil, err
	}
	return j.Tree(ctx, root)
}

func (js *journals) Ops(ctx context.Context, id harness.ScopeID) ([]harness.Op, error) {
	j, err := js.holding(ctx, id)
	if err != nil {
		return nil, err
	}
	return j.Ops(ctx, id)
}

// holding returns the journal that holds the scope id.
func (js *journals) holding(ctx context.Context, id harness.ScopeID) (*local.Journal, error) {
	js.mu.Lock()
	all := slices.Clone(js.all)
	js.mu.Unlock()
	for _, j := range all {
		if _, err := j.Scope(ctx, id); err == nil {
			return j, nil
		}
	}
	return nil, fmt.Errorf("no scope %s", id)
}

// Budget is a model that replies until its replies cost Max, and fails each
// prompt after that.
type Budget struct {
	Model harness.Model
	Max   harness.Micro

	mu    sync.Mutex
	spent harness.Micro
}

func (b *Budget) Reply(ctx context.Context, p harness.Prompt, send func(harness.Delta)) (harness.Reply, error) {
	b.mu.Lock()
	spent := b.spent
	b.mu.Unlock()
	if spent >= b.Max {
		return harness.Reply{}, fmt.Errorf("the run spent its $%.2f", float64(b.Max)/1e6)
	}
	reply, err := b.Model.Reply(ctx, p, send)
	b.mu.Lock()
	b.spent += reply.Cost
	b.mu.Unlock()
	return reply, err
}
