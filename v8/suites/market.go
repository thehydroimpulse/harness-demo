package suites

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/systems"
)

// Market is the market suite of one person: real wakes of their market goal,
// kept as cases, each run again on goal, the goal's current record, with the
// tool results the real run got, then judged on its writing. Its cases hold
// what that person's tools returned, so they live in the journal as that
// person's records, never in this repository.
func Market(cases []evals.Case, goal harness.Record) evals.Suite {
	run := make([]evals.Case, 0, len(cases))
	for _, c := range cases {
		if !isWake(c.Input) {
			continue
		}
		c.Records = withRecord(c.Records, harness.Write{ID: goal.ID, Kind: goal.Kind, Body: goal.Body})
		c.Input = withGoal(c.Input, goal.Exact())
		run = append(run, c)
	}
	return evals.Suite{Name: MarketName, Program: MarketWake, Grant: 3_000_000, Cases: run, Grader: marketGrader{}}
}

// MarketName is the market suite's name.
const MarketName = "market"

// isWake reports whether input is a goal wake's, which lists the events
// that woke it. A case kept from a step inside a run holds that step's input
// instead, and the suite leaves it out.
func isWake(input json.RawMessage) bool {
	var wake struct {
		Events []json.RawMessage `json:"events"`
	}
	return json.Unmarshal(input, &wake) == nil && wake.Events != nil
}

// withGoal is a wake's input with goal as the goal it serves, so every
// case runs on the goal as it stands, whatever its real run's input held.
// An input that is not a JSON object is left as it is.
func withGoal(input json.RawMessage, goal harness.RecordVersion) json.RawMessage {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(input, &fields); err != nil || fields == nil {
		return input
	}
	encoded, err := json.Marshal(goal)
	if err != nil {
		return input
	}
	fields["goal"] = encoded
	out, err := json.Marshal(fields)
	if err != nil {
		return input
	}
	return out
}

// withRecord is records with w in place of the record of its id, or with w
// added.
func withRecord(records []harness.Write, w harness.Write) []harness.Write {
	out := make([]harness.Write, 0, len(records)+1)
	for _, r := range records {
		if r.ID != w.ID {
			out = append(out, r)
		}
	}
	return append(out, w)
}

// marketGrader grades a wake of the market goal on what it keeps and how it
// writes, by the charter's rules. A case passes when the run kept a valid
// day record, gave a decision exactly when the real run did, kept at most
// one notice, proposed a system's new version only on the version it changes,
// answered each reply on its open proposals, answered in the charter's shape
// with what it rests on as links to ids the run was given, and the judge
// found its writing follows the charter's writing rules.
type marketGrader struct{}

// marketExpectation is what the real run did, as host.RunCase keeps it.
type marketExpectation struct {
	Writes []harness.Write `json:"writes"`
}

// wakeResult is what market-wake returns: the wake's reply and the judge's
// verdict on its writing.
type wakeResult struct {
	Reply   string   `json:"answer"`
	Writing judgment `json:"writing"`
}

// judgment is the judge's verdict on a wake's writing.
type judgment struct {
	Pick string `json:"pick"`
	Why  string `json:"why"`
}

// Problem returns what the judge found wrong with the writing, or "".
func (j judgment) Problem() string {
	if j.Pick == "follows" {
		return ""
	}
	return "the writing breaks the charter's rules: " + j.Why
}

// take is the day record's body, in the charter's shape.
type take struct {
	Headline string           `json:"headline"`
	Order    []string         `json:"order"`
	Decision *json.RawMessage `json:"decision"`
}

// takeDecision is a take's decision, in the charter's shape.
type takeDecision struct {
	Symphony string             `json:"symphony"`
	Action   string             `json:"action"`
	Share    float64            `json:"share"`
	To       map[string]float64 `json:"to"`
	Because  string             `json:"because"`
	By       string             `json:"by"`
}

// notice is a notice record's body, in the charter's shape.
type notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Level string `json:"level"`
}

// maxAnswerWords is the longest answer that passes.
const maxAnswerWords = 160

// closingLine is the answer's last line: the decision, then the notice.
var closingLine = regexp.MustCompile(`(?i)decision.*notice`)

func (marketGrader) Grade(ctx context.Context, c evals.Case, o evals.Outcome) (evals.Grade, error) {
	if o.Fault != "" {
		return evals.Grade{Reason: "faulted: " + o.Fault}, nil
	}
	var want marketExpectation
	if err := json.Unmarshal(c.Expected, &want); err != nil {
		return evals.Grade{}, err
	}
	var got wakeResult
	if err := json.Unmarshal(o.Result, &got); err != nil {
		return evals.Grade{}, err
	}
	for _, check := range []func() string{
		func() string { return checkAnswer(got.Reply) },
		func() string { return checkRefs(c, got.Reply) },
		func() string { return checkKept(ctx, o, want) },
		func() string { return checkReads(ctx, o) },
		got.Writing.Problem,
	} {
		if reason := check(); reason != "" {
			return evals.Grade{Reason: reason}, nil
		}
	}
	return evals.Grade{Passed: true, Reason: "kept a valid take, the real run's decision or none, and answered in shape with its links, read each tool result once, by the writing rules"}, nil
}

// checkAnswer returns what is wrong with an answer's shape, or "": bullets
// that open with a bold label, then one line for the decision and the
// notice, in at most maxAnswerWords words.
func checkAnswer(answer string) string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(answer), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "no answer"
	}
	if n := len(strings.Fields(refLink.ReplaceAllString(answer, "$1"))); n > maxAnswerWords {
		return fmt.Sprintf("the answer has %d words, more than %d", n, maxAnswerWords)
	}
	last := lines[len(lines)-1]
	if strings.HasPrefix(last, "-") || !closingLine.MatchString(last) {
		return fmt.Sprintf("the answer does not end with the decision and the notice: %q", cut(last))
	}
	for _, line := range lines[:len(lines)-1] {
		if !strings.HasPrefix(line, "- **") {
			return fmt.Sprintf("a line is not a bullet with a bold label: %q", cut(line))
		}
	}
	return ""
}

// refLink is a link to something the app opens, [label](kind:id): its label,
// kind and id.
var refLink = regexp.MustCompile(`\[([^\]]+)\]\(([a-z]+):([^)\s]+)\)`)

// refKinds are the kinds a link can name, as the app draws them.
var refKinds = map[string]bool{
	"fund": true, "graph": true, "symphony": true, "rule": true, "run": true, "program": true,
	"session": true, "filing": true, "record": true, "eval": true, "person": true, "backtest": true,
}

// checkRefs returns what is wrong with the links in an answer, or "": it
// links at least one thing, each link names a kind the app draws, and each id
// is one the run was given, in its input, its records or its tools' results,
// so no link points at nothing.
func checkRefs(c evals.Case, answer string) string {
	links := refLink.FindAllStringSubmatch(answer, -1)
	if len(links) == 0 {
		return "the answer links none of what it rests on"
	}
	given := givenText(c)
	for _, l := range links {
		kind, id := l[2], l[3]
		if !refKinds[kind] {
			return fmt.Sprintf("a link names %q, a kind the app does not draw", kind)
		}
		// A rule, a filing and a backtest join ids the run read: each part was given. A backtest's window is its own.
		joined := kind == "rule" || kind == "filing" || kind == "backtest"
		for part := range strings.SplitSeq(strings.SplitN(id, "=", 2)[0], "/") {
			if joined && !strings.Contains(given, part) {
				return fmt.Sprintf("a link names %s:%s, and the run was given no %q", kind, id, part)
			}
		}
		if !joined && !strings.Contains(given, id) {
			return fmt.Sprintf("a link names %s:%s, which nothing the run was given holds", kind, id)
		}
	}
	return ""
}

// givenText is everything the run of c was given, as text: its input, its
// records and its tools' results.
func givenText(c evals.Case) string {
	var b strings.Builder
	b.Write(c.Input)
	for _, r := range c.Records {
		b.WriteString(string(r.ID))
		b.Write(r.Body)
	}
	for _, t := range c.Tools {
		if out, err := json.Marshal(t.Result); err == nil {
			b.Write(out)
		}
	}
	return b.String()
}

// checkReads returns how often the run called a tool again with the same
// input, or "". Cells share no variables, so a wake whose first cell
// returns all of market.day(), cut to the cell's limit, reads it again in
// each later cell, as the real wakes of 2026-12-01 did three and four times.
func checkReads(ctx context.Context, o evals.Outcome) string {
	scopes, err := o.Journal.Tree(ctx, o.Root)
	if err != nil {
		return err.Error()
	}
	calls := map[harness.Digest]int{}
	for _, sc := range scopes {
		ops, err := o.Journal.Ops(ctx, sc.ID)
		if err != nil {
			return err.Error()
		}
		for _, op := range ops {
			if op.Kind == harness.ToolOp {
				calls[op.Digest]++
			}
		}
	}
	repeated := 0
	for _, n := range calls {
		if n > 1 {
			repeated += n - 1
		}
	}
	if repeated > 0 {
		return fmt.Sprintf("called a tool with an input it already read (%d repeat calls), where the first cell could return only what the wake needs", repeated)
	}
	return ""
}

// checkKept returns what is wrong with the records the run kept, or "".
func checkKept(ctx context.Context, o evals.Outcome, want marketExpectation) string {
	days, err := o.Journal.Records(ctx, harness.Query{Kind: "day"})
	if err != nil {
		return err.Error()
	}
	var wanted *take
	for _, w := range want.Writes {
		if w.Kind == "day" {
			wanted = &take{}
			if err := json.Unmarshal(w.Body, wanted); err != nil {
				return fmt.Sprintf("the real run's take: %v", err)
			}
		}
	}
	var kept []harness.Record
	for _, d := range days {
		if d.Scope != "" {
			kept = append(kept, d)
		}
	}
	switch {
	case wanted == nil && len(kept) > 0:
		return fmt.Sprintf("kept %s, where the real run kept no take", kept[0].ID)
	case wanted != nil && len(kept) == 0:
		return "kept no take"
	case wanted != nil:
		if reason := checkTake(kept[len(kept)-1], hasDecision(wanted)); reason != "" {
			return reason
		}
	}
	notices, err := o.Journal.Records(ctx, harness.Query{Kind: "notice"})
	if err != nil {
		return err.Error()
	}
	count := 0
	for _, n := range notices {
		if n.Scope == "" {
			continue
		}
		count++
		var body notice
		if err := json.Unmarshal(n.Body, &body); err != nil {
			return fmt.Sprintf("%s: %v", n.ID, err)
		}
		if body.Title == "" || len([]rune(body.Title)) > 80 || (body.Level != "act" && body.Level != "fyi") {
			return fmt.Sprintf("%s needs a title of at most 80 characters and a level of act or fyi", n.ID)
		}
	}
	if count > 1 {
		return fmt.Sprintf("kept %d notices, more than one", count)
	}
	if reason := checkSystemProposals(ctx, o.Journal); reason != "" {
		return reason
	}
	return checkReplies(ctx, o.Journal)
}

// checkReplies returns the first open proposal whose thread still needs an
// answer after the run, or "".
func checkReplies(ctx context.Context, j harness.Journal) string {
	waiting, err := j.Records(ctx, harness.Query{Kind: harness.ProposalKind, Where: json.RawMessage(`{"status":"open","needsAnswer":true}`)})
	if err != nil {
		return err.Error()
	}
	if len(waiting) > 0 {
		return fmt.Sprintf("left the reply on %s unanswered", waiting[0].ID)
	}
	return ""
}

// system is a system record's body, as far as a proposal must keep it.
type system struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Amount string `json:"amount"`
}

// checkSystemProposals returns what is wrong with a proposal the run kept
// that changes a person's system, or "": it reads the version it changes,
// keeps the system's name and amount, and its source compiles.
func checkSystemProposals(ctx context.Context, j harness.Journal) string {
	proposals, err := j.Records(ctx, harness.Query{Kind: harness.ProposalKind})
	if err != nil {
		return err.Error()
	}
	for _, r := range proposals {
		var p harness.Proposal
		if r.Scope == "" || json.Unmarshal(r.Body, &p) != nil {
			continue
		}
		for _, w := range p.Transition.Writes {
			if w.Kind != goals.SystemKind {
				continue
			}
			if reason := checkSystemWrite(ctx, j, p.Transition.Reads, w); reason != "" {
				return fmt.Sprintf("%s: %s", r.ID, reason)
			}
		}
	}
	return ""
}

// checkSystemWrite returns what is wrong with w, a proposed version of a
// system, or "".
func checkSystemWrite(ctx context.Context, j harness.Journal, reads []harness.RecordVersion, w harness.Write) string {
	var next system
	if err := json.Unmarshal(w.Body, &next); err != nil || next.Source == "" {
		return fmt.Sprintf("%s needs a system's body with its source", w.ID)
	}
	if _, err := systems.Compile(next.Name, next.Source); err != nil {
		return fmt.Sprintf("%s does not compile: %v", w.ID, err)
	}
	current, err := j.Records(ctx, harness.Query{ID: w.ID})
	if err != nil {
		return err.Error()
	}
	if len(current) == 0 {
		return ""
	}
	if !slices.Contains(reads, current[0].Exact()) {
		return fmt.Sprintf("does not read %s version %d, the one it changes", w.ID, current[0].Version)
	}
	var was system
	if err := json.Unmarshal(current[0].Body, &was); err != nil {
		return err.Error()
	}
	if next.Name != was.Name || next.Amount != was.Amount {
		return fmt.Sprintf("%s changes the name or amount, where a proposal changes only the source", w.ID)
	}
	return ""
}

// checkTake returns what is wrong with the take kept in rec, or "": a
// headline of at most 80 characters, an order, and a decision exactly when
// the real run gave one, in the charter's shape.
func checkTake(rec harness.Record, wantDecision bool) string {
	var t take
	if err := json.Unmarshal(rec.Body, &t); err != nil {
		return fmt.Sprintf("%s: %v", rec.ID, err)
	}
	if t.Headline == "" || len([]rune(t.Headline)) > 80 {
		return fmt.Sprintf("%s needs a headline of at most 80 characters", rec.ID)
	}
	if len(t.Order) == 0 {
		return fmt.Sprintf("%s orders no items", rec.ID)
	}
	if got := hasDecision(&t); got != wantDecision {
		if got {
			return fmt.Sprintf("%s gives a decision, where the real run gave none", rec.ID)
		}
		return fmt.Sprintf("%s gives no decision, where the real run gave one", rec.ID)
	}
	if !wantDecision {
		return ""
	}
	var d takeDecision
	if err := json.Unmarshal(*t.Decision, &d); err != nil {
		return fmt.Sprintf("%s decision: %v", rec.ID, err)
	}
	if d.Symphony == "" || (d.Action != "keep" && d.Action != "cash" && d.Action != "part_cash") || d.Share < 0 || d.Share > 1 || d.Because == "" {
		return fmt.Sprintf("%s decision needs a symphony, an action of keep, cash or part_cash, a share from 0 to 1 and the key it rests on", rec.ID)
	}
	if _, err := time.Parse(time.RFC3339, d.By); err != nil {
		return fmt.Sprintf("%s decision: by is not an RFC 3339 time: %q", rec.ID, d.By)
	}
	return ""
}

// hasDecision reports whether t gives a decision.
func hasDecision(t *take) bool {
	return t.Decision != nil && string(*t.Decision) != "null"
}
