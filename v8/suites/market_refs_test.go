package suites

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
)

// TestCheckRefs passes an answer whose links name ids the run was given, and
// fails one with no links, an unknown kind or an id nothing gave it.
func TestCheckRefs(t *testing.T) {
	c := evals.Case{
		Input: json.RawMessage(`{"events":[{"id":"wake/u1/2026-12-01"}]}`),
		Tools: evals.HeldTools{{Result: harness.ToolResult{Output: json.RawMessage(`{"symphonies":[{"id":"nasdaq-trend","checks":[{"id":"c-qqq"}]}],"funds":["QQQ","SOXL"]}`)}}},
	}
	for answer, want := range map[string]string{
		"- **Trend** [QQQ](fund:QQQ) holds [the Nasdaq line](rule:nasdaq-trend/c-qqq) on [Dec. 1](session:2026-12-01).": "",
		"- **Trend** QQQ holds its line.":                                              "links none",
		"- **Trend** [QQQ](ticker:QQQ) holds.":                                         "a kind the app does not draw",
		"- **Trend** [TQQQ](fund:TQQQ) holds.":                                         "nothing the run was given holds",
		"- **Trend** [a rule](rule:nasdaq-trend/c-iwm)":                                `given no "c-iwm"`,
		"- **Trend** [the 180-day line](backtest:nasdaq-trend/c-qqq=180) trades less.": "",
		"- **Trend** [the 180-day line](backtest:kmlm/c-qqq=180) trades less.":         `given no "kmlm"`,
	} {
		got := checkRefs(c, answer)
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("checkRefs(%q) = %q, want %q", answer, got, want)
		}
	}
}

// TestCheckAnswerCountsLabels counts a link as its label, so links never push
// an answer over maxAnswerWords.
func TestCheckAnswerCountsLabels(t *testing.T) {
	bullet := "- **Trend** " + strings.Repeat("[QQQ](fund:QQQ) ", maxAnswerWords-10) + "\nNo decision. No notice."
	if got := checkAnswer(bullet); got != "" {
		t.Errorf("checkAnswer = %q, want no problem", got)
	}
}
