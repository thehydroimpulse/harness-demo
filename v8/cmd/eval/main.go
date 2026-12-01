// Command eval runs a suite of the harness's evals (see package suites) and
// grades each case. Each result goes to stdout as a JSON line, and the
// totals to stderr.
//
// By default every model call is answered from the suite's held replies,
// which costs nothing, and a prompt with no reply held fails its case. With
// -live, a live model replies to those through the Cloudflare AI Gateway
// (CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_API_TOKEN), and -record keeps its
// replies in the suite's replies file, without those no prompt needs any
// more. Record again after changing a program or a prompt:
//
//	go run ./cmd/eval -live -record
//
// A live run of every case runs each case twice, and marks a case whose
// grade differs unstable. Recording every case gates the change: its report
// replaces the suite's kept report only when it does as well on the holdout
// cases (see evals.Gate). The suites tests then hold the held replies to
// that report in CI.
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
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/anthropic"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	"github.com/thehydroimpulse/harness-demo/harness/openai"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

func main() {
	name := flag.String("suite", "rlm-notes", "the suite to run: rlm-notes, collab, consolidate or short")
	split := flag.String("split", "", "run only the cases of this split, dev or holdout")
	model := flag.String("model", "anthropic/claude-opus-5.5", "the model the loop asks")
	maxTokens := flag.Int("max-tokens", 32000, "the most each turn may write")
	recall := flag.String("recall", "recall", "the recall program cells run, at version v1")
	parallel := flag.Int("parallel", 8, "cases run at once")
	only := flag.String("cases", "", "run only the cases whose id matches this regular expression")
	live := flag.Bool("live", false, "answer prompts with no reply held with the live model, which costs money")
	record := flag.Bool("record", false, "keep the live model's replies in the suite's replies file")
	maxLost := flag.Int("max-lost", 0, "how many holdout cases the kept report passes that a recording may fail")
	flag.Parse()

	suite, err := suites.Named(*name)
	if err != nil {
		log.Fatal(err)
	}
	every := *split == "" && *only == ""
	if *split != "" {
		suite = suite.Subset(evals.Split(*split))
	}
	if *only != "" {
		match, err := regexp.Compile(*only)
		if err != nil {
			log.Fatal(err)
		}
		var cases []evals.Case
		for _, c := range suite.Cases {
			if match.MatchString(c.ID) {
				cases = append(cases, c)
			}
		}
		suite.Cases = cases
	}
	var gateway, stability harness.Model
	if *live {
		gateway = makeGateway(*model)
	}
	if *live && every {
		stability = gateway
	}
	path := suites.RepliesPath(suite.Name)
	replies, err := suites.HeldReplies(suite.Name, gateway)
	if err != nil {
		log.Fatal(err)
	}
	r, err := suites.Runner(replies)
	if err != nil {
		log.Fatal(err)
	}
	r.Parallel = *parallel
	// Held replies repeat, so only a live second run shows a case that is
	// unstable.
	r.StabilityModel = stability
	params := map[string]any{"model": *model, "maxTokens": *maxTokens, "recall": harness.Program{Name: *recall, Version: "v1"}}
	report, err := r.Run(context.Background(), time.Now().UTC().Format("20060102T150405Z"), suite, params)
	if err != nil {
		log.Fatal(err)
	}
	out := json.NewEncoder(os.Stdout)
	for _, res := range report.Results {
		if err := out.Encode(res); err != nil {
			log.Fatal(err)
		}
		if !res.Passed {
			fmt.Fprintf(os.Stderr, "%s: %s\n", res.Case, res.Reason)
		}
		if res.Unstable {
			fmt.Fprintf(os.Stderr, "%s: unstable\n", res.Case)
		}
	}
	held, asked := replies.Counts()
	for _, s := range []evals.Split{evals.Dev, evals.Holdout} {
		if score, ok := report.Scores[s]; ok {
			fmt.Fprintf(os.Stderr, "%s %d/%d  ", s, score.Passed, score.Cases)
		}
	}
	fmt.Fprintf(os.Stderr, "%d model calls (%d held, %d live), %.0f%% of input cached, $%.4f\n",
		report.Dialogs, held, asked, 100*report.Usage.CacheShare(), float64(report.Cost)/1e6)
	if *record {
		// A run of only some cases keeps the replies of the others.
		if *only == "" {
			replies.Prune()
		}
		if err := save(replies, path); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "kept the replies in %s\n", path)
	}
	if *record && every {
		if err := gate(report, suite.Name, evals.Gate{MaxLost: *maxLost}); err != nil {
			log.Fatal(err)
		}
	}
}

// gate keeps report as the suite's report when it passes the gate next to
// the kept one, or when none is kept, and fails otherwise.
func gate(report evals.Report, suite string, g evals.Gate) error {
	path := suites.ReportPath(suite)
	kept, ok, err := suites.KeptReport(suite)
	if err != nil {
		return err
	}
	if ok {
		v := g.Compare(kept, report)
		fmt.Fprintf(os.Stderr, "holdout %d/%d, kept %d/%d, lost %v, gained %v, unstable %v\n",
			v.Candidate.Passed, v.Candidate.Cases, v.Live.Passed, v.Live.Cases, v.Lost, v.Gained, v.Unstable)
		if !v.Passed {
			return fmt.Errorf("the recording does not pass the gate, so %s stays as it was", path)
		}
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "kept the report in %s\n", path)
	return nil
}

func makeGateway(model string) harness.Model {
	account, token := os.Getenv("CLOUDFLARE_ACCOUNT_ID"), os.Getenv("CLOUDFLARE_API_TOKEN")
	if strings.HasPrefix(model, "openai/") {
		return openai.Gateway(http.DefaultClient, account, "harness", token)
	}
	return anthropic.Gateway(http.DefaultClient, account, "harness", token)
}

func save(replies *evals.Replies, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := replies.WriteTo(f); err != nil {
		return err
	}
	return f.Close()
}
