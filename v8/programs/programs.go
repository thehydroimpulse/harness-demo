// Package programs holds the harness's TypeScript programs, compiled for the
// v8 engine: rlm, the RLM loop. Goal, the RLM loop on a goal's wake, which
// keeps an episode. Consolidate, which turns episodes into notes. Cell,
// which runs the code a model writes.
// Probe, an agent's pass over a span of a page. Llm and judge, which ask the model once (harness.llmQuery and harness.judge in
// @harness/sdk). Recall, what a cell's recall(question) runs unless the task
// names another.
package programs

import (
	"embed"

	"github.com/thehydroimpulse/harness-demo/harness"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
)

//go:embed *.ts
var sources embed.FS

var (
	RLM  = harness.Program{Name: "rlm", Version: "v1"}
	Goal = harness.Program{Name: "goal", Version: "v1"}
	// Consolidate turns the episodes goal keeps into notes.
	Consolidate = harness.Program{Name: "consolidate", Version: "v1"}
	Cell        = harness.Program{Name: "cell", Version: "v1"}
	LLM         = harness.Program{Name: "llm", Version: "v1"}
	Judge       = harness.Program{Name: "judge", Version: "v1"}
	Recall      = harness.Program{Name: "recall", Version: "v1"}
	// RecallRecent is a recall program that also ranks newer notes first.
	RecallRecent = harness.Program{Name: "recall-recent", Version: "v1"}
	// Probe is an agent's pass over a span of a page a person writes.
	Probe = harness.Program{Name: "probe", Version: "v1"}
)

// Load compiles each program to a script that defines main, as the engine
// runs it. tsc checks the types (see tsconfig.json).
func Load() (map[harness.Program]string, error) {
	scripts := map[harness.Program]string{}
	for _, p := range []harness.Program{RLM, Goal, Consolidate, Cell, LLM, Judge, Recall, RecallRecent, Probe} {
		source, err := sources.ReadFile(p.Name + ".ts")
		if err != nil {
			return nil, err
		}
		if scripts[p], err = v8.Compile(p.Name, string(source)); err != nil {
			return nil, err
		}
	}
	return scripts, nil
}

// Source is the TypeScript of a built-in program's file, such as recall.ts.
func Source(name string) ([]byte, error) {
	return sources.ReadFile(name)
}
