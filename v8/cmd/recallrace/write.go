package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

// system is what the model that writes a recall program receives.
const system = `You write a recall program for an agent's memory. The agent keeps notes as records of kind "note", and a cell calls recall(question) when it needs them. Recall runs your program: a TypeScript module that exports main(input: { question: string }, host: Host): HarnessRecord[], returning the notes that may bear on the question, the note that answers it first, at most 50.

The host it reads notes through:

declare interface HarnessRecord { id: string; version: number; kind: string; body: unknown; scope: string; at: string }
declare interface Query {
  id?: string;
  kind?: string;
  prefix?: string;      // ids that start with it
  where?: object;       // a JSON object each body contains
  search?: string;      // any of its words in the id or body, ranked by BM25
  limit?: number;
}
host.query(q: Query): HarnessRecord[]  // the latest version of each record, synchronous

Date.now, new Date() and Math.random throw. Call program with the whole module's source. Each time, you get back how it did on the training questions and up to three it missed; write another to do better. Your program is judged afterwards on other notes and questions, about other things and worded otherwise, so it must not depend on how these ones are worded or how their ids look.`

// write has the model write recall programs, raced on questions after each
// one on questions of w, and returns the best by how many questions it answered first.
func write(ctx context.Context, model harness.Model, name string, race race, w world, questions []int, rounds int) (entrant, error) {
	base, err := race.run(ctx, w, nil, questions)
	if err != nil {
		return entrant{}, err
	}
	defaults, err := programs.Source("recall.ts")
	if err != nil {
		return entrant{}, err
	}
	prompt := harness.Prompt{
		Model:  name,
		System: system,
		Functions: []harness.Function{{
			Name:        "program",
			Description: "Race a recall program on the training questions.",
			Input:       json.RawMessage(`{"type":"object","properties":{"source":{"type":"string","description":"The TypeScript module."}},"required":["source"],"additionalProperties":false}`),
		}},
		Messages:  []harness.Message{{Role: "user", Text: "The default recall program:\n\n```ts\n" + string(defaults) + "```\n\n" + feedback(base[0])}},
		MaxTokens: 16000,
	}
	best := entrant{}
	bestFirst := -1
	var spent harness.Micro
	for round := 1; round <= rounds; round++ {
		reply, err := model.Reply(ctx, prompt, func(harness.Delta) {})
		if err != nil {
			return entrant{}, err
		}
		spent += reply.Cost
		prompt.Messages = append(prompt.Messages, reply.Message)
		if len(reply.Calls) == 0 {
			prompt.Messages = append(prompt.Messages, harness.Message{Role: "user", Text: "Call program with your source."})
			continue
		}
		var results []harness.Result
		for _, call := range reply.Calls {
			var in struct {
				Source string `json:"source"`
			}
			if err := json.Unmarshal(call.Input, &in); err != nil {
				results = append(results, harness.Result{Call: call.ID, Output: err.Error(), Failed: true})
				continue
			}
			e := entrant{name: fmt.Sprintf("written-%d", round), source: in.Source}
			raced, err := race.run(ctx, w, []entrant{e}, questions)
			if err != nil {
				return entrant{}, err
			}
			r := raced[len(raced)-1]
			log.Print(r.summary())
			if r.failed == "" && r.first() > bestFirst {
				best, bestFirst = e, r.first()
			}
			results = append(results, harness.Result{Call: call.ID, Output: feedback(r), Failed: r.failed != ""})
		}
		prompt.Messages = append(prompt.Messages, harness.Message{Role: "user", Results: results})
	}
	log.Printf("writing cost $%.4f", float64(spent)/1e6)
	if bestFirst < 0 {
		return entrant{}, fmt.Errorf("the model wrote no program that ran")
	}
	best.name = "written"
	return best, nil
}

// feedback is how r did, as the model reads it.
func feedback(r result) string {
	if r.failed != "" {
		return "It failed: " + r.failed
	}
	var b strings.Builder
	b.WriteString(strings.TrimPrefix(r.summary(), r.name+": ") + ".")
	for i, m := range r.misses {
		if i == 3 {
			break
		}
		fmt.Fprintf(&b, "\n\nMissed: %q\nThe note that answers it: %s %s\nWhat it returned first:", m.question, m.want.ID, m.want.Body)
		for j, n := range m.found {
			if j == 5 {
				break
			}
			fmt.Fprintf(&b, "\n%d. %s %s", j+1, n.ID, n.Body)
		}
	}
	return b.String()
}
