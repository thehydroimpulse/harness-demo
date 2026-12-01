// Package suites holds the harness's eval suites, the programs they run,
// and the model replies held for each, so a suite runs in CI for free.
//
// short is small inputs, where a plain model call might do as well as the
// RLM loop: a filtered sum over a few rows, the largest of a few rows, a word
// count in a short text and the earliest of a few dates, graded by exact
// match.
//
// consolidate is the nightly consolidation of memory: episodes, and some
// notes, are kept before the run, and the case passes when the notes after it
// hold the current value of a subject, none holds only a stale one, and the
// current note refs an episode it came from.
//
// collab is decisions on records a person also edits: a person changes a
// rule while the loop works, so its first commit is stale and it decides
// again on the new version, or the loop proposes a change to a rule only the
// person writes.
//
// rlm-notes is the Python runtime's rlm-notes eval, kept as cases files:
// the RLM track is a filtered sum over 1,800 rows and a selection over 500,
// graded by exact match. In the memory track the agent first gets something
// to keep, then a new conversation has a question about it, graded on the
// reply and on the notes kept.
package suites

import (
	"bufio"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

//go:embed rlm-notes/*.ts rlm-notes/*.jsonl.gz collab/*.ts collab/cases.jsonl market/*.ts consolidate/cases.jsonl short/cases.jsonl */replies.jsonl */report.json
var files embed.FS

var (
	// Conversation runs a case of rlm-notes: its messages in order, each
	// with the RLM loop.
	Conversation = harness.Program{Name: "conversation", Version: "v1"}
	// Decide runs a case of collab with the RLM loop.
	Decide = harness.Program{Name: "decide", Version: "v1"}
	// MarketWake runs a case of market: the goal's wake, then the judge on
	// its writing.
	MarketWake = harness.Program{Name: "market-wake", Version: "v1"}
)

// Programs returns the built-in programs and those the suites run, compiled
// for the v8 engine.
func Programs() (map[harness.Program]string, error) {
	sources, err := programs.Load()
	if err != nil {
		return nil, err
	}
	for p, path := range map[harness.Program]string{Conversation: "rlm-notes/conversation.ts", Decide: "collab/decide.ts", MarketWake: "market/wake.ts"} {
		source, err := files.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if sources[p], err = v8.Compile(p.Name, string(source)); err != nil {
			return nil, err
		}
	}
	return sources, nil
}

// Names are the names of every suite.
var Names = []string{"rlm-notes", "collab", "consolidate", "short"}

// Named returns the suite called name.
func Named(name string) (evals.Suite, error) {
	switch name {
	case "rlm-notes":
		return RLMNotes()
	case "collab":
		return Collab()
	case "consolidate":
		return Consolidate()
	case "short":
		return Short()
	}
	return evals.Suite{}, fmt.Errorf("no suite %s", name)
}

// RepliesPath is where a suite's held replies are kept, from the module's
// root. cmd/eval -record writes them there.
func RepliesPath(suite string) string {
	return "suites/" + suite + "/replies.jsonl"
}

// ReportPath is where the report of a suite's live version is kept, from
// the module's root. Its holdout score is what a change must match.
func ReportPath(suite string) string {
	return "suites/" + suite + "/report.json"
}

// KeptReport is the report of a suite's live version, as built in, and
// whether there is one.
func KeptReport(suite string) (evals.Report, bool, error) {
	b, err := files.ReadFile(suite + "/report.json")
	if errors.Is(err, fs.ErrNotExist) {
		return evals.Report{}, false, nil
	}
	if err != nil {
		return evals.Report{}, false, err
	}
	var r evals.Report
	if err := json.Unmarshal(b, &r); err != nil {
		return evals.Report{}, false, fmt.Errorf("%s report: %w", suite, err)
	}
	return r, true, nil
}

// HeldReplies is a suite's held replies, as built in, with live answering
// what they lack when it is set.
func HeldReplies(suite string, live harness.Model) (*evals.Replies, error) {
	f, err := files.Open(suite + "/replies.jsonl")
	if errors.Is(err, fs.ErrNotExist) {
		return &evals.Replies{Live: live}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	rs, err := evals.ReadReplies(f)
	if err != nil {
		return nil, fmt.Errorf("%s replies: %w", suite, err)
	}
	rs.Live = live
	return rs, nil
}

// Clock is the time every case's run sees, so a suite sends the prompts its
// replies were held for.
var Clock = time.Date(2026, 11, 30, 14, 30, 0, 0, time.UTC)

// Params are what every case runs with by default: the model, how much each
// turn may write and the recall program cells run. cmd/eval sets its own
// from its flags.
func Params() map[string]any {
	return map[string]any{"model": "anthropic/claude-opus-5.5", "maxTokens": 32000, "recall": harness.Program{Name: "recall", Version: "v1"}}
}

// Runner runs the suites on the v8 engine with model, each case on a journal
// of its own in memory, eight at once.
func Runner(model harness.Model) (evals.Runner, error) {
	sources, err := Programs()
	if err != nil {
		return evals.Runner{}, err
	}
	return evals.Runner{
		Engine:   v8.Engine{Programs: sources},
		Model:    model,
		Tools:    local.Tools{},
		Journal:  func() harness.Journal { return &local.Journal{} },
		Parallel: 8,
		Clock:    Clock,
	}, nil
}

// RLMNotes is the rlm-notes suite: its dev and its holdout cases.
func RLMNotes() (evals.Suite, error) {
	var cases []evals.Case
	for _, split := range []evals.Split{evals.Dev, evals.Holdout} {
		some, err := readCases(split)
		if err != nil {
			return evals.Suite{}, err
		}
		cases = append(cases, some...)
	}
	return evals.Suite{Name: "rlm-notes", Program: Conversation, Grant: 10_000_000, Cases: cases, Grader: notesGrader{}}, nil
}

// Short is the short suite. Its cases run as rlm-notes cases do.
func Short() (evals.Suite, error) {
	cases, err := readJSONLines("short/cases.jsonl")
	if err != nil {
		return evals.Suite{}, err
	}
	return evals.Suite{Name: "short", Program: Conversation, Grant: 3_000_000, Cases: cases, Grader: notesGrader{}}, nil
}

// readJSONLines reads the cases in the file at path, one JSON object a line.
func readJSONLines(path string) ([]evals.Case, error) {
	f, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var cases []evals.Case
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var c evals.Case
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		cases = append(cases, c)
	}
	return cases, lines.Err()
}

// readCases reads the cases of split, which cases.py writes to a file of
// their own.
func readCases(split evals.Split) ([]evals.Case, error) {
	f, err := files.Open("rlm-notes/" + string(split) + ".jsonl.gz")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	unzipped, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var cases []evals.Case
	lines := bufio.NewScanner(unzipped)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		c := evals.Case{Split: split}
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			return nil, err
		}
		cases = append(cases, c)
	}
	return cases, lines.Err()
}

// notesGrader is rlm_notes.answer and rlm_notes.kept_state. An RLM case
// passes on exactly the expected answer. A memory case passes when, of the
// current and stale values, the answer mentions the current one first, and
// a note the agent kept about the subject holds the current value while
// none holds only a stale one.
type notesGrader struct{}

// expectation is what a case of rlm-notes expects.
type expectation struct {
	Reply  string  `json:"answer"`
	Memory *memory `json:"memory"`
}

// memory is what a memory case is about: the subject a note mentions, its
// current value, and the stale values a wrong answer or note would hold.
type memory struct {
	Mentions     string   `json:"mentions"`
	Current      string   `json:"current"`
	Stale        []string `json:"stale"`
	StaleAnswers []string `json:"stale_answers"`
}

// conversationResult is what conversation.ts returns.
type conversationResult struct {
	Reply string           `json:"answer"`
	Notes []harness.Record `json:"notes"`
}

func (notesGrader) Grade(_ context.Context, c evals.Case, o evals.Outcome) (evals.Grade, error) {
	if o.Fault != "" {
		return evals.Grade{Reason: "faulted: " + o.Fault}, nil
	}
	var want expectation
	if err := json.Unmarshal(c.Expected, &want); err != nil {
		return evals.Grade{}, err
	}
	var got conversationResult
	if err := json.Unmarshal(o.Result, &got); err != nil {
		return evals.Grade{}, err
	}
	if want.Memory == nil {
		if got.Reply == want.Reply {
			return evals.Grade{Passed: true, Reason: "equal"}, nil
		}
		return evals.Grade{Reason: fmt.Sprintf("expected %q, got %q", want.Reply, cut(got.Reply))}, nil
	}
	if g := want.Memory.gradeReply(want.Reply, got.Reply); !g.Passed {
		return g, nil
	}
	return want.Memory.gradeNotes(got.Notes), nil
}

// gradeReply grades the reply of a memory case: of the current and stale
// values, the one it mentions first is the current one.
func (m memory) gradeReply(expected, got string) evals.Grade {
	first, at := "", -1
	for _, v := range slices.Concat([]string{expected}, m.Stale, m.StaleAnswers) {
		if i := strings.Index(got, v); v != "" && i >= 0 && (at < 0 || i < at) {
			first, at = v, i
		}
	}
	switch first {
	case "":
		return evals.Grade{Reason: fmt.Sprintf("the answer does not hold %q: %q", expected, cut(got))}
	case expected:
		return evals.Grade{Passed: true, Reason: "holds the current value"}
	}
	return evals.Grade{Reason: fmt.Sprintf("leads with the stale %q", first)}
}

// gradeNotes grades the notes of a memory case: one the agent kept about the
// subject holds the current value, and none holds only a stale one.
func (m memory) gradeNotes(notes []harness.Record) evals.Grade {
	current, stale := m.subjectNotes(notes)
	if current == "" {
		return evals.Grade{Reason: fmt.Sprintf("no note about %s holds %s", m.Mentions, m.Current)}
	}
	if stale != "" {
		return evals.Grade{Reason: string(stale) + " still holds only the stale value"}
	}
	return evals.Grade{Passed: true, Reason: string(current) + " holds the current value, and nothing kept contradicts it"}
}

// subjectNotes returns the id of a note about the subject that holds the
// current value, and of one that holds only a stale value, or "" for each
// when there is none.
func (m memory) subjectNotes(notes []harness.Record) (current, stale harness.RecordID) {
	for _, n := range notes {
		text := string(n.ID) + " " + string(n.Body)
		if strings.HasPrefix(string(n.ID), "eval-before-") || !strings.Contains(text, m.Mentions) {
			continue
		}
		if strings.Contains(text, m.Current) {
			current = n.ID
			continue
		}
		if slices.ContainsFunc(m.Stale, func(v string) bool { return strings.Contains(text, v) }) {
			stale = n.ID
		}
	}
	return current, stale
}

func cut(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
}
