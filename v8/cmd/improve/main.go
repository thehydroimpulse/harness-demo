// Command improve has a model rewrite one of the built-in programs, such as
// rlm.ts, and keeps the version that does best on a suite. Each version runs
// the suite's dev cases on the target model -runs times, and the writer sees
// its passes and the cases it missed most often. It never sees a holdout case.
// The best version then runs the holdout cases -runs times, next to the
// program as it is. It passes when evals.Gate passes it on the cases every run
// agrees on, and when its fewest holdout passes beat the most of the program
// as it is, so a gain inside the target's run-to-run spread does not pass. The
// best version's source is written to -out, for a person to read and take in
// with a pull request.
//
//	go run ./cmd/improve -program rlm -suite rlm-notes -target openai/gpt-6-luna -out /tmp/rlm.ts
//
// Every run is live, through the Cloudflare AI Gateway (CLOUDFLARE_ACCOUNT_ID
// and CLOUDFLARE_API_TOKEN), so it costs money: with a cheap target, mostly
// the writer's turns.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/anthropic"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/harness/openai"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// system is what the writer receives.
const system = `You improve a program of an agent harness. The program is a TypeScript module run by a V8 engine with the @harness/sdk imports it already has. Its default export keeps its signature. Date.now, new Date() and Math.random throw.

Each time you call program with the whole module's source, it runs an eval suite's training cases on a smaller model, several times, and you get back its score and some of the cases it missed. Write another version to do better. Each version is judged afterwards on other cases that you never see, about other things and worded otherwise, so a change must help the model in general and must not depend on how these cases are worded. Change what the misses point to, keep the rest, and say in one line what you changed before each call.

Never put a training case's names, ids, values, units or phrasing in the program, not even as an example: a version that names them does not run. Write each change as a rule about what kind of thing went wrong, in words of your own, so it holds for a case you have not seen.`

func main() {
	program := flag.String("program", "rlm", "the built-in program to rewrite, at version v1")
	name := flag.String("suite", "rlm-notes", "the suite that judges it")
	target := flag.String("target", "openai/gpt-6-luna", "the model the suite runs on")
	writer := flag.String("writer", "anthropic/claude-opus-5.5", "the model that rewrites the program")
	rounds := flag.Int("rounds", 4, "how many versions the writer may try")
	runs := flag.Int("runs", 3, "how many times each version runs each case")
	out := flag.String("out", "", "where to write the best version's source")
	flag.Parse()

	ctx := context.Background()
	suite, err := suites.Named(*name)
	if err != nil {
		log.Fatal(err)
	}
	sources, err := suites.Programs()
	if err != nil {
		log.Fatal(err)
	}
	original, err := programs.Source(*program + ".ts")
	if err != nil {
		log.Fatal(err)
	}
	r := race{
		suite:   suite,
		target:  *target,
		model:   gateway(*target),
		sources: sources,
		program: harness.Program{Name: *program, Version: "v1"},
		runs:    *runs,
	}
	baseline, err := r.run(ctx, evals.Dev, string(original))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("as it is: dev %s, $%.4f", baseline.score(evals.Dev), baseline.dollars())

	w := writing{model: gateway(*writer), prompt: harness.Prompt{
		Model:  *writer,
		System: system,
		Functions: []harness.Function{{
			Name:        "program",
			Description: "Run a version of the program on the suite's training cases.",
			Input:       json.RawMessage(`{"type":"object","properties":{"source":{"type":"string","description":"The TypeScript module."}},"required":["source"],"additionalProperties":false}`),
		}},
		Messages: []harness.Message{{Role: "user", Text: fmt.Sprintf("The program %s.ts as it is:\n\n```ts\n%s```\n\nOn %s it does this:\n\n%s",
			*program, original, *target, baseline.feedback(suite))}},
		MaxTokens: 32000,
	}}
	best, bestReport := string(original), baseline
	words := caseWords{}
	words.add(baseline.feedback(suite))
	for round := 1; round <= *rounds; round++ {
		calls, err := w.next(ctx)
		if err != nil {
			log.Fatal(err)
		}
		var results []harness.Result
		for _, call := range calls {
			var in struct {
				Source string `json:"source"`
			}
			if err := json.Unmarshal(call.Input, &in); err != nil {
				results = append(results, harness.Result{Call: call.ID, Output: err.Error(), Failed: true})
				continue
			}
			if copied := words.copied(in.Source, string(original)); len(copied) > 0 {
				log.Printf("version %d: not run, it names %v", round, copied)
				results = append(results, harness.Result{Call: call.ID, Failed: true,
					Output: fmt.Sprintf("It did not run: it names %s from the training cases. Write the change as a rule in words of your own.", strings.Join(copied, ", "))})
				continue
			}
			report, err := r.run(ctx, evals.Dev, in.Source)
			if err != nil {
				results = append(results, harness.Result{Call: call.ID, Output: "It did not run: " + err.Error(), Failed: true})
				continue
			}
			log.Printf("version %d: dev %s, $%.4f", round, report.score(evals.Dev), report.dollars())
			if report.passed(evals.Dev) > bestReport.passed(evals.Dev) {
				best, bestReport = in.Source, report
			}
			feedback := report.feedback(suite)
			words.add(feedback)
			results = append(results, harness.Result{Call: call.ID, Output: feedback})
		}
		w.prompt.Messages = append(w.prompt.Messages, harness.Message{Role: "user", Results: results})
	}
	log.Printf("writing cost $%.4f", float64(w.spent)/1e6)
	if best == string(original) {
		log.Print("no version did better on dev than the program as it is")
		return
	}
	live, err := r.run(ctx, evals.Holdout, string(original))
	if err != nil {
		log.Fatal(err)
	}
	candidate, err := r.run(ctx, evals.Holdout, best)
	if err != nil {
		log.Fatal(err)
	}
	v := (evals.Gate{}).Compare(live.merged(), candidate.merged())
	clear := candidate.fewest(evals.Holdout) > live.most(evals.Holdout)
	log.Printf("holdout: as it is %s, best %s", live.score(evals.Holdout), candidate.score(evals.Holdout))
	log.Printf("gate on the cases every run agrees on: as it is %d/%d, best %d/%d, lost %v, gained %v, passed %v",
		v.Live.Passed, v.Live.Cases, v.Candidate.Passed, v.Candidate.Cases, v.Lost, v.Gained, v.Passed)
	log.Printf("passed: %v (gate %v, fewest passes of the best above the most as it is %v)", v.Passed && clear, v.Passed, clear)
	if *out != "" {
		if err := os.WriteFile(*out, []byte(best), 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote the best version to %s", *out)
	}
}

// race runs a suite on the target model with a version of one program.
type race struct {
	suite   evals.Suite
	target  string
	model   harness.Model
	sources map[harness.Program]string
	program harness.Program
	runs    int
}

// run runs the cases of split with source as the program, r.runs times, and
// returns the reports.
func (r race) run(ctx context.Context, split evals.Split, source string) (outcome, error) {
	script, err := v8.Compile(r.program.Name, source)
	if err != nil {
		return outcome{}, err
	}
	sources := map[harness.Program]string{}
	for p, s := range r.sources {
		sources[p] = s
	}
	sources[r.program] = script
	runner := evals.Runner{
		Engine:   v8.Engine{Programs: sources},
		Model:    r.model,
		Tools:    local.Tools{},
		Journal:  func() harness.Journal { return &local.Journal{} },
		Parallel: 8,
		Clock:    time.Date(2026, 11, 30, 14, 30, 0, 0, time.UTC),
	}
	params := map[string]any{"model": r.target, "maxTokens": 32000, "recall": programs.Recall}
	var o outcome
	for i := range r.runs {
		id := fmt.Sprintf("%s-%d", time.Now().UTC().Format("20060102T150405Z"), i+1)
		report, err := runner.Run(ctx, id, r.suite.Subset(split), params)
		if err != nil {
			return outcome{}, err
		}
		o.reports = append(o.reports, report)
	}
	return o, nil
}

// outcome is the reports of one version's runs, as the writer reads them.
type outcome struct{ reports []evals.Report }

// passed is how many cases of split passed, over every run.
func (o outcome) passed(split evals.Split) int {
	n := 0
	for _, r := range o.reports {
		n += r.Scores[split].Passed
	}
	return n
}

// fewest is the fewest cases of split one run passed.
func (o outcome) fewest(split evals.Split) int {
	n := -1
	for _, r := range o.reports {
		if p := r.Scores[split].Passed; n < 0 || p < n {
			n = p
		}
	}
	return n
}

// most is the most cases of split one run passed.
func (o outcome) most(split evals.Split) int {
	n := 0
	for _, r := range o.reports {
		n = max(n, r.Scores[split].Passed)
	}
	return n
}

// score is the passes of each run, such as "54, 57, 55 of 64".
func (o outcome) score(split evals.Split) string {
	var runs []string
	cases := 0
	for _, r := range o.reports {
		runs = append(runs, fmt.Sprint(r.Scores[split].Passed))
		cases = r.Scores[split].Cases
	}
	return fmt.Sprintf("%s of %d", strings.Join(runs, ", "), cases)
}

func (o outcome) dollars() float64 {
	var cost harness.Micro
	for _, r := range o.reports {
		cost += r.Cost
	}
	return float64(cost) / 1e6
}

// merged is one report of every case: passed when it passed in every run, and
// unstable when the runs disagree, so evals.Gate compares only the cases every
// run agrees on.
func (o outcome) merged() evals.Report {
	merged := evals.Report{Results: append([]evals.Result(nil), o.reports[0].Results...)}
	for _, r := range o.reports[1:] {
		passed := map[string]bool{}
		for _, res := range r.Results {
			passed[res.Case] = res.Passed
		}
		for i, res := range merged.Results {
			if passed[res.Case] != res.Passed {
				merged.Results[i].Unstable = true
			}
		}
	}
	return merged
}

// feedback is the dev passes of each run and up to four of the cases missed
// most often: what each asked and why it failed.
func (o outcome) feedback(suite evals.Suite) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Passed %s training cases in its %d runs.", o.score(evals.Dev), len(o.reports))
	misses := map[string]int{}
	reasons := map[string]string{}
	var order []string
	for _, r := range o.reports {
		for _, res := range r.Results {
			if res.Passed {
				continue
			}
			if misses[res.Case] == 0 {
				order = append(order, res.Case)
			}
			misses[res.Case]++
			reasons[res.Case] = res.Reason
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return misses[order[i]] > misses[order[j]] })
	for _, id := range order[:min(4, len(order))] {
		fmt.Fprintf(&b, "\n\nMissed %s in %d of %d runs: %s", id, misses[id], len(o.reports), reasons[id])
		for _, c := range suite.Cases {
			if c.ID == id {
				fmt.Fprintf(&b, "\nIt asked: %s", asked(c.Input))
			}
		}
	}
	return b.String()
}

// asked is the text of a case's messages, or its question, cut short.
func asked(input json.RawMessage) string {
	var in struct {
		Question string `json:"question"`
		Messages []struct {
			Text  string `json:"text"`
			Fresh bool   `json:"fresh"`
		} `json:"messages"`
	}
	if json.Unmarshal(input, &in) != nil {
		return ""
	}
	if in.Question != "" {
		return cut(in.Question, 600)
	}
	var lines []string
	for i, m := range in.Messages {
		fresh := ""
		if m.Fresh {
			fresh = " (a new conversation)"
		}
		lines = append(lines, fmt.Sprintf("message %d%s: %s", i+1, fresh, cut(m.Text, 400)))
	}
	return strings.Join(lines, "\n")
}

// caseWords holds the distinctive words of the training cases the writer was
// shown: ids and values with a digit in them, such as project-123 or 0.69, and
// codes in capitals, such as SEK.
type caseWords map[string]bool

var distinctive = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._-]*[0-9][A-Za-z0-9._-]*|\b[A-Z]{3,}\b`)

// add keeps the distinctive words of text that are three characters or more.
func (w caseWords) add(text string) {
	for _, word := range distinctive.FindAllString(text, -1) {
		if word = strings.TrimRight(word, "._-"); len(word) >= 3 {
			w[word] = true
		}
	}
}

// copied returns the words of w that source holds and original does not.
func (w caseWords) copied(source, original string) []string {
	var found []string
	for word := range w {
		if strings.Contains(source, word) && !strings.Contains(original, word) {
			found = append(found, word)
		}
	}
	sort.Strings(found)
	return found
}

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// writing is the writer's conversation, and what it has spent.
type writing struct {
	model  harness.Model
	prompt harness.Prompt
	spent  harness.Micro
}

// next returns the calls of the writer's next version. A reply without a call
// gets a reminder to call program, once.
func (w *writing) next(ctx context.Context) ([]harness.Call, error) {
	for range 2 {
		reply, err := w.model.Reply(ctx, w.prompt, func(harness.Delta) {})
		if err != nil {
			return nil, err
		}
		w.spent += reply.Cost
		w.prompt.Messages = append(w.prompt.Messages, reply.Message)
		if len(reply.Calls) > 0 {
			return reply.Calls, nil
		}
		w.prompt.Messages = append(w.prompt.Messages, harness.Message{Role: "user", Text: "Call program with your source."})
	}
	return nil, fmt.Errorf("the writer gave no version")
}

func gateway(model string) harness.Model {
	account, token := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_API_TOKEN")
	if strings.HasPrefix(model, "openai/") {
		return openai.Gateway(http.DefaultClient, account, "harness", token)
	}
	return anthropic.Gateway(http.DefaultClient, account, "harness", token)
}
