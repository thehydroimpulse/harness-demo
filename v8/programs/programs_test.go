package programs_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/anthropic"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

var start = time.Date(2026, 11, 25, 14, 30, 0, 0, time.UTC)

// trend is a stand-in for glud's trend tool.
var tools = local.Tools{"trend": func(_ context.Context, input json.RawMessage) (harness.ToolResult, error) {
	var in struct{ Ticker string }
	if err := json.Unmarshal(input, &in); err != nil {
		return harness.ToolResult{}, err
	}
	if in.Ticker != "QQQ" {
		return harness.ToolResult{Failed: "no data for " + in.Ticker}, nil
	}
	return harness.ToolResult{Output: json.RawMessage(`{"ticker":"QQQ","close":520.4,"sma200":498.1,"above":true}`)}, nil
}}

// run runs the RLM loop on task to its end, as scope id of j, and returns
// the scope.
func run(t *testing.T, j *local.Journal, id harness.ScopeID, model harness.Model, task string) harness.Scope {
	t.Helper()
	return finish(t, j, id, programs.RLM, model, task)
}

// finish runs program p on input to its end, as scope id of j, and returns
// the scope.
func finish(t *testing.T, j *local.Journal, id harness.ScopeID, p harness.Program, model harness.Model, input string) harness.Scope {
	t.Helper()
	sources, err := programs.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := harness.Runner{Journal: j, Engine: v8.Engine{Programs: sources}, Model: model, Tools: tools}
	ctx := context.Background()
	if err := j.Open(ctx, harness.Scope{ID: id, Program: p, Input: json.RawMessage(input), Grant: 500_000}); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if err := r.Tick(ctx, start); err != nil {
			t.Fatal(err)
		}
		s, err := j.Scope(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		switch s.State.(type) {
		case harness.Done, harness.Faulted:
			return s
		}
	}
	t.Fatal("the loop did not end")
	return harness.Scope{}
}

func TestRLM(t *testing.T) {
	model, asked := scripted([]step{
		{code: "const t = market.trend({ ticker: input.ticker });\nreturn { above: t.above, gap: t.close - t.sma200 };"},
		{code: "return market.trend({ ticker: \"XYZ\" });"},
		{answer: "QQQ is above its 200 day line."},
	})
	a := answer(t, run(t, &local.Journal{}, "q", model, `{"question":"Is QQQ above its 200 day line?","context":{"ticker":"QQQ"},"tools":"trend({ticker})"}`))
	// The question, then a turn, its result and a system message twice, then
	// the answer.
	if a.Reply != "QQQ is above its 200 day line." || a.Turns != 3 || a.Cost != 3000 || len(a.Messages) != 8 {
		t.Errorf("answer = %+v", a)
	}
	prompts := *asked
	// Each rerun replays the dialogs, so the model was asked once a turn.
	if len(prompts) != 3 {
		t.Fatalf("prompts = %d, want 3", len(prompts))
	}
	last := prompts[2].Messages
	if len(last) != 7 || prompts[2].Functions[0].Name != "run" {
		t.Fatalf("prompt = %+v", prompts[2])
	}
	want := []harness.Result{{Call: "call_1", Output: `{"above":true,"gap":22.299999999999955}`}}
	if !reflect.DeepEqual(last[2].Results, want) || !reflect.DeepEqual(last[3], harness.Message{Role: "system", Text: "Turn 2 of 12. If what you have answers the question, answer now."}) {
		t.Errorf("messages = %+v", last)
	}
	failed := last[5].Results[0]
	if !failed.Failed || !strings.Contains(failed.Output, "The cell failed: q/") || !strings.Contains(failed.Output, "no data for XYZ") {
		t.Errorf("result = %+v", failed)
	}
	// The earlier prompts are the start of the last one, unchanged.
	if !reflect.DeepEqual(prompts[1].Messages, last[:4]) {
		t.Errorf("the conversation changed: %+v", prompts[1].Messages)
	}
}

// A cell that submits ends the loop with its answer, and the first message
// describes the context.
func TestRLMSubmit(t *testing.T) {
	model, asked := scripted([]step{
		{code: "submit(String(input.rows.filter((r) => r.valid).length));"},
	})
	a := answer(t, run(t, &local.Journal{}, "q", model, `{"question":"How many rows are valid?","context":{"rows":[{"id":1,"valid":true},{"id":2,"valid":false},{"id":3,"valid":true}]}}`))
	// The submitted call has its result, so the conversation can go on.
	if a.Reply != "2" || a.Turns != 1 || len(a.Messages) != 3 || len(a.Messages[2].Results) != 1 {
		t.Errorf("answer = %+v", a)
	}
	first := (*asked)[0].Messages[0].Text
	if !strings.Contains(first, `input is an object:
- rows: an array of 3 items, the first {"id":1,"valid":true}.`) {
		t.Errorf("first message = %s", first)
	}
}

// The last turn must give the answer.
func TestRLMLastTurn(t *testing.T) {
	model, asked := scripted([]step{{code: "return 1;"}, {answer: "1"}})
	a := answer(t, run(t, &local.Journal{}, "q", model, `{"question":"What is one?","maxTurns":2}`))
	last := (*asked)[1].Messages
	if a.Reply != "1" || last[len(last)-1].Text != "This is the last turn of 2. Answer now: submit the answer from a cell, or reply with it." {
		t.Errorf("answer = %+v, messages = %+v", a, last)
	}
}

// A note one conversation keeps is there for a new one on the same journal,
// and an answer's messages carry the conversation on.
func TestRLMNotes(t *testing.T) {
	j := &local.Journal{}
	keep, _ := scripted([]step{
		{code: "host.commit({ writes: [{ id: \"launch/nova\", kind: \"note\", body: \"nova launches 2026-12-01\" }, { id: \"launch/vega\", kind: \"note\", body: \"vega launches 2026-11-03\" }] }); return null;"},
		{answer: "ok"},
	})
	first := answer(t, run(t, j, "keep", keep, `{"question":"nova launches 2026-12-01 and vega 2026-11-03."}`))
	recall, prompts := scripted([]step{
		{code: "return recall(\"When does vega launch?\").map((n) => n.body);"},
		{answer: "2026-11-03"},
	})
	history, err := json.Marshal(first.Messages)
	if err != nil {
		t.Fatal(err)
	}
	second := answer(t, run(t, j, "recall", recall, `{"question":"When does vega launch?","history":`+string(history)+`}`))
	if second.Reply != "2026-11-03" {
		t.Errorf("answer = %+v", second)
	}
	// recall puts the note that matches best first.
	last := (*prompts)[1].Messages
	if !reflect.DeepEqual(last[:5], first.Messages) || len(last) != 9 || last[7].Results[0].Output != `["vega launches 2026-11-03","nova launches 2026-12-01"]` {
		t.Errorf("messages = %+v", last)
	}
}

// A conversation can write a recall program, and a later task can name it.
func TestRLMRecallProgram(t *testing.T) {
	j := &local.Journal{}
	write, _ := scripted([]step{
		{code: "host.commit({ writes: [{ id: \"program/forgetful@v1\", kind: \"program\", body: { source: \"export function main(input: { question: string }): string { return `I forget ${input.question}`; }\" } }] }); return null;"},
		{answer: "written"},
	})
	answer(t, run(t, j, "write", write, `{"question":"Write a recall program that forgets."}`))
	model, prompts := scripted([]step{
		{code: "return recall(\"anything\");"},
		{answer: "nothing kept"},
	})
	answer(t, run(t, j, "q", model, `{"question":"What do you know?","recall":{"name":"forgetful","version":"v1"}}`))
	if got := (*prompts)[1].Messages[2].Results[0].Output; got != `"I forget anything"` {
		t.Errorf("recall = %s", got)
	}
}

// The record "recall" chooses the recall program for every loop whose task
// names none.
func TestRLMRecallChosen(t *testing.T) {
	j := &local.Journal{}
	write, _ := scripted([]step{
		{code: "host.commit({ writes: [{ id: \"program/forgetful@v1\", kind: \"program\", body: { source: \"export function main(input: { question: string }): string { return `I forget ${input.question}`; }\" } }, { id: \"recall\", kind: \"recall\", body: { name: \"forgetful\", version: \"v1\" } }] }); return null;"},
		{answer: "chosen"},
	})
	answer(t, run(t, j, "write", write, `{"question":"Recall by forgetting from now on."}`))
	model, prompts := scripted([]step{
		{code: "return recall(\"anything\");"},
		{answer: "nothing kept"},
	})
	answer(t, run(t, j, "q", model, `{"question":"What do you know?"}`))
	if got := (*prompts)[1].Messages[2].Results[0].Output; got != `"I forget anything"` {
		t.Errorf("recall = %s", got)
	}
}

// llm prompts once and returns the text.
func TestLLM(t *testing.T) {
	model, asked := scripted([]step{{answer: "  Yes.\n"}})
	s := finish(t, &local.Journal{}, "q", programs.LLM, model, `{"prompt":"Is QQQ above its line?","system":"Answer in a word."}`)
	if !reflect.DeepEqual(s.State, harness.Done{Result: json.RawMessage(`"Yes."`)}) {
		t.Errorf("scope = %+v", s.State)
	}
	p := (*asked)[0]
	if p.System != "Answer in a word." || p.Messages[0].Text != "Is QQQ above its line?" || p.Model != "anthropic/claude-opus-5.5" {
		t.Errorf("prompt = %+v", p)
	}
}

// judge picks one of the options. A pick that is not one gets one more turn.
func TestJudge(t *testing.T) {
	model, asked := scripted([]step{
		{decide: `{"pick":"maybe","why":"unsure"}`},
		{decide: `{"pick":"wake","why":"odds crossed 50%"}`},
	})
	s := finish(t, &local.Journal{}, "q", programs.Judge, model, `{"question":"Wake the agent?","options":["wake","wait"],"context":{"odds":0.62}}`)
	if !reflect.DeepEqual(s.State, harness.Done{Result: json.RawMessage(`{"pick":"wake","why":"odds crossed 50%"}`)}) {
		t.Errorf("scope = %+v", s.State)
	}
	prompts := *asked
	if len(prompts) != 2 || prompts[0].Messages[0].Text != "Wake the agent?\n\nOptions: wake, wait\n\nContext:\n{\"odds\":0.62}" {
		t.Fatalf("prompts = %+v", prompts)
	}
	retry := prompts[1].Messages[2].Results[0]
	if !retry.Failed || retry.Output != "Call decide once, with pick one of wake, wait." {
		t.Errorf("result = %+v", retry)
	}
}

// A program on the sdk calls the judge as a child, out of its own grant.
func TestHarnessJudge(t *testing.T) {
	sources, err := programs.Load()
	if err != nil {
		t.Fatal(err)
	}
	attention := harness.Program{Name: "attention", Version: "v1"}
	if sources[attention], err = v8.Compile("attention", `
import { harness } from "@harness/sdk";

export default function attention(input: { odds: number }): string {
  const { pick, why } = harness.judge({ question: "Wake the agent?", options: ["wake", "wait"], context: input, grant: 10_000 });
  return pick === "wake" ? why : "quiet";
}`); err != nil {
		t.Fatal(err)
	}
	model, _ := scripted([]step{{decide: `{"pick":"wake","why":"odds crossed 50%"}`}})
	j := &local.Journal{}
	r := harness.Runner{Journal: j, Engine: v8.Engine{Programs: sources}, Model: model}
	ctx := context.Background()
	if err := j.Open(ctx, harness.Scope{ID: "a", Program: attention, Input: json.RawMessage(`{"odds":0.62}`), Grant: 50_000}); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := r.Tick(ctx, start); err != nil {
			t.Fatal(err)
		}
	}
	s, err := j.Scope(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.State, harness.Done{Result: json.RawMessage(`"odds crossed 50%"`)}) {
		t.Errorf("scope = %+v", s.State)
	}
}

// A judge that never picks one of the options faults.
func TestJudgeNoPick(t *testing.T) {
	model, _ := scripted([]step{{answer: "wake"}, {answer: "wake, surely"}})
	s := finish(t, &local.Journal{}, "q", programs.Judge, model, `{"question":"Wake the agent?","options":["wake","wait"]}`)
	if f, ok := s.State.(harness.Faulted); !ok || !strings.Contains(f.Reason, "no pick after 2 turns") {
		t.Errorf("scope = %+v", s.State)
	}
}

// step is one turn of a scripted model: a cell to run, a call of decide
// with its input, or the answer.
type step struct{ code, decide, answer string }

// scripted is a model that takes steps in order, and the prompts it was
// asked.
func scripted(steps []step) (harness.Model, *[]harness.Prompt) {
	var prompts []harness.Prompt
	return local.Model(func(_ context.Context, p harness.Prompt, _ func(harness.Delta)) (harness.Reply, error) {
		prompts = append(prompts, p)
		s := steps[len(prompts)-1]
		reply := harness.Reply{Stop: harness.StopEnd, Text: s.answer, Cost: 1000}
		if s.code != "" {
			input, err := json.Marshal(map[string]string{"code": s.code})
			if err != nil {
				return harness.Reply{}, err
			}
			reply.Calls = []harness.Call{{ID: fmt.Sprintf("call_%d", len(prompts)), Name: "run", Input: input}}
		}
		if s.decide != "" {
			reply.Calls = []harness.Call{{ID: fmt.Sprintf("call_%d", len(prompts)), Name: "decide", Input: json.RawMessage(s.decide)}}
		}
		turn, err := json.Marshal(reply)
		if err != nil {
			return harness.Reply{}, err
		}
		reply.Message = harness.Message{Role: "assistant", Turn: turn}
		return reply, nil
	}), &prompts
}

type result struct {
	Reply    string            `json:"answer"`
	Turns    int               `json:"turns"`
	Cost     int               `json:"cost"`
	Messages []harness.Message `json:"messages"`
}

// answer is the loop's answer, from a scope that is done.
func answer(t *testing.T, s harness.Scope) result {
	t.Helper()
	done, ok := s.State.(harness.Done)
	if !ok {
		t.Fatalf("scope %s = %+v", s.ID, s.State)
	}
	var a result
	if err := json.Unmarshal(done.Result, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// TestRLMLive runs the loop with the real model through the AI Gateway, for
// a few cents, only with LIVE_TESTS=1.
func TestRLMLive(t *testing.T) {
	if os.Getenv("LIVE_TESTS") != "1" {
		t.Skip("set LIVE_TESTS=1 to call the model")
	}
	model := anthropic.Gateway(http.DefaultClient, os.Getenv("CLOUDFLARE_ACCOUNT_ID"), "harness", os.Getenv("CLOUDFLARE_API_TOKEN"))
	a := answer(t, run(t, &local.Journal{}, "q", model, `{"question":"How far is QQQ above its 200 day moving average, in percent of the average? Round to one decimal.","context":{"ticker":"QQQ"},"tools":"trend({ticker}) returns {ticker, close, sma200, above}"}`))
	t.Logf("answer %q in %d turns for %d micro-USD", a.Reply, a.Turns, a.Cost)
	if !strings.Contains(a.Reply, "4.5") || a.Turns < 2 {
		t.Errorf("answer = %+v", a)
	}
}

// TestGoalWake runs a goal's wake: the charter opens the conversation as
// its head, and the events reach the loop by id and version.
func TestGoalWake(t *testing.T) {
	j := &local.Journal{}
	g := harness.Goal{
		ID:      "goal/qqq",
		Charter: "Keep QQQ's risk under 2% a day.",
		Program: programs.Goal,
		Grant:   400_000,
		Wakes:   map[string]harness.On{"readings": {Kind: "reading"}},
	}
	// The goal record alone, without its wakes, so the test opens the wake
	// itself.
	body, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	tr := harness.Transition{Writes: []harness.Write{{ID: g.ID, Kind: harness.GoalKind, Body: body}}}
	if _, err := (harness.Person{ID: "daniel", Journal: j}).Commit(context.Background(), start, tr); err != nil {
		t.Fatal(err)
	}
	model, asked := scripted([]step{{answer: "Nothing to do."}})
	input := `{"sub":"readings","events":[{"id":"reading/qqq","version":1,"kind":"reading","body":{"odds":0.3},"scope":"","at":"2026-11-25T14:30:00Z"}],"goal":{"id":"goal/qqq","version":1}}`
	a := answer(t, finish(t, j, "goal/qqq/readings/reading/qqq@1", programs.Goal, model, input))
	if a.Reply != "Nothing to do." {
		t.Errorf("answer = %+v", a)
	}
	p := (*asked)[0]
	if p.Head != 1 || len(p.Messages) != 2 || p.Messages[0].Text != "You keep the goal goal/qqq: Keep QQQ's risk under 2% a day." ||
		!strings.Contains(p.Messages[1].Text, "reading/qqq@1 (reading)") {
		t.Errorf("prompt = %+v", p)
	}
	episodes, err := j.Records(context.Background(), harness.Query{Kind: "episode"})
	if err != nil {
		t.Fatal(err)
	}
	if len(episodes) != 1 || episodes[0].ID != "episode/qqq/readings/reading/qqq@1" ||
		!strings.Contains(string(episodes[0].Body), `"answer":"Nothing to do."`) {
		t.Fatalf("episodes = %+v", episodes)
	}
	refs, err := j.Refs(context.Background(), episodes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].To != (harness.RecordVersion{ID: "goal/qqq", Version: 1}) {
		t.Errorf("refs = %+v", refs)
	}
}

// TestConsolidate checks that consolidate shows the loop the episodes kept
// since its last run, marks how far it got, and skips the loop when no
// episode is new.
func TestConsolidate(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	daniel := harness.Person{ID: "daniel", Journal: j}
	g := harness.Goal{ID: "goal/memory", Charter: "Keep what the agent learns.", Program: programs.Consolidate, Grant: 400_000,
		Wakes: map[string]harness.On{"nightly": {Cron: "0 3 * * *"}}}
	body, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range []harness.Write{
		{ID: g.ID, Kind: harness.GoalKind, Body: body},
		{ID: "note/nova", Kind: "note", Body: json.RawMessage(`"nova-4577 launches 2026-12-01."`)},
		{ID: "episode/qqq/b", Kind: "episode", Body: json.RawMessage(`{"answer":"nova-4577 now launches 2026-12-05."}`)},
		{ID: "episode/qqq/a", Kind: "episode", Body: json.RawMessage(`{"answer":"Nothing to do."}`)},
	} {
		if _, err := daniel.Commit(ctx, start.Add(time.Duration(i)*time.Minute), harness.Transition{Writes: []harness.Write{w}}); err != nil {
			t.Fatal(err)
		}
	}
	model, asked := scripted([]step{{code: `host.commit({ writes: [{ id: "note/nova", kind: "note", body: "nova-4577 launches 2026-12-05." }],
		refs: [{ from: "note/nova", to: { id: input.episodes[0].id, version: 1 }, label: "from" }] }); submit("note/nova");`}})
	input := `{"sub":"nightly","events":[],"goal":{"id":"goal/memory","version":1}}`
	if s := finish(t, j, "goal/memory/nightly/1", programs.Consolidate, model, input); !strings.Contains(string(s.State.(harness.Done).Result), `"episodes":2`) {
		t.Fatalf("scope = %+v", s.State)
	}
	if text := (*asked)[0].Messages[1].Text; !strings.Contains(text, "Consolidate memory.") {
		t.Errorf("question = %s", text)
	}
	refs, err := j.Refs(ctx, "note/nova")
	if err != nil {
		t.Fatal(err)
	}
	// The episodes come oldest first, so the first is episode/qqq/b.
	if len(refs) != 1 || refs[0].To.ID != "episode/qqq/b" {
		t.Errorf("note refs = %+v", refs)
	}
	marks, err := j.Records(ctx, harness.Query{ID: "consolidation/memory"})
	if err != nil {
		t.Fatal(err)
	}
	if len(marks) != 1 || string(marks[0].Body) != `{"through":"2026-11-25T14:33:00Z"}` {
		t.Fatalf("marks = %+v", marks)
	}
	if s := finish(t, j, "goal/memory/nightly/2", programs.Consolidate, model, input); !strings.Contains(string(s.State.(harness.Done).Result), `"episodes":0`) {
		t.Errorf("second wake = %+v", s.State)
	}
	if len(*asked) != 1 {
		t.Errorf("asked %d times, want 1", len(*asked))
	}
}

// TestConsolidateProposals checks that consolidate shows the loop the
// proposals a person settled or replied on, with their edits and thread, in
// the question and the input. An open proposal with no thread stays out.
func TestConsolidateProposals(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	daniel := harness.Person{ID: "daniel", Journal: j}
	g := harness.Goal{ID: "goal/memory", Charter: "Keep what the agent learns.", Program: programs.Consolidate, Grant: 400_000,
		Wakes: map[string]harness.On{"nightly": {Cron: "0 3 * * *"}}}
	body, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	proposal := func(status harness.ProposalStatus, replies ...harness.ProposalReply) json.RawMessage {
		b, err := json.Marshal(harness.Proposal{
			Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market/daniel", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"Watch TQQQ."}`)}}},
			Reason:     "SOXL left every symphony.",
			Status:     status,
			Edits:      map[harness.RecordID]json.RawMessage{"goal/market/daniel": json.RawMessage(`{"charter":"Watch TQQQ and SOXL."}`)},
			Replies:    replies,
		})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for i, w := range []harness.Write{
		{ID: g.ID, Kind: harness.GoalKind, Body: body},
		{ID: "proposal/charter", Kind: harness.ProposalKind, Body: proposal(harness.ProposalAccepted, harness.ProposalReply{By: "daniel", Text: "Keep SOXL until it has been out a month."})},
		{ID: "proposal/quiet", Kind: harness.ProposalKind, Body: proposal(harness.ProposalOpen)},
	} {
		if _, err := daniel.Commit(ctx, start.Add(time.Duration(i)*time.Minute), harness.Transition{Writes: []harness.Write{w}}); err != nil {
			t.Fatal(err)
		}
	}
	model, asked := scripted([]step{{code: `const p = input.proposals[0];
		host.commit({ writes: [{ id: "note/soxl", kind: "note", body: input.proposals.length + " " + p.status + " " + p.edits["goal/market/daniel"].charter + " " + p.replies[0].text }],
		refs: [{ from: "note/soxl", to: { id: p.id, version: p.version }, label: "from" }] }); submit("note/soxl");`}})
	input := `{"sub":"nightly","events":[],"goal":{"id":"goal/memory","version":1}}`
	if s := finish(t, j, "goal/memory/nightly/1", programs.Consolidate, model, input); !strings.Contains(string(s.State.(harness.Done).Result), `"episodes":0`) {
		t.Fatalf("scope = %+v", s.State)
	}
	if text := (*asked)[0].Messages[1].Text; !strings.Contains(text, "input.proposals are the agent's proposals") {
		t.Errorf("question = %s", text)
	}
	notes, err := j.Records(ctx, harness.Query{ID: "note/soxl"})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || string(notes[0].Body) != `"1 accepted Watch TQQQ and SOXL. Keep SOXL until it has been out a month."` {
		t.Fatalf("notes = %+v", notes)
	}
	refs, err := j.Refs(ctx, "note/soxl")
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].To != (harness.RecordVersion{ID: "proposal/charter", Version: 1}) {
		t.Errorf("note refs = %+v", refs)
	}
	if s := finish(t, j, "goal/memory/nightly/2", programs.Consolidate, model, input); !strings.Contains(string(s.State.(harness.Done).Result), `"answer":"none"`) {
		t.Errorf("second wake = %+v", s.State)
	}
}
