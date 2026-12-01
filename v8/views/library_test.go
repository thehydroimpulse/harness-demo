package views

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
)

func TestLibraryScript(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	if err := j.Open(ctx, harness.Scope{ID: "compose/jobs/1", Program: harness.Program{Name: "compose"}}); err != nil {
		t.Fatal(err)
	}
	seq := 0
	write := func(id harness.RecordID, body any) {
		t.Helper()
		raw, _ := json.Marshal(body)
		seq++
		if _, err := j.Commit(ctx, "compose/jobs/1", harness.Op{Seq: seq, Kind: harness.CommitOp}, harness.Transition{Writes: []harness.Write{{ID: id, Kind: "program", Body: raw}}}); err != nil {
			t.Fatal(err)
		}
	}
	library := &Library{Journal: j, Embedded: map[string]string{"jobs": `export default function Jobs() { return "kept"; }`}}

	kept, err := library.Script(ctx, "jobs")
	if err != nil || !strings.Contains(kept, `"kept"`) {
		t.Fatalf("jobs before a version ships: %q %v, want the embedded view", kept, err)
	}
	write("program/jobs@2", ProgramFiles{View: `export default function Jobs() { return "two"; }`})
	two, err := library.Script(ctx, "jobs@2")
	if err != nil || !strings.Contains(two, `"two"`) {
		t.Fatalf("jobs@2: %q %v", two, err)
	}
	if got, _ := library.Script(ctx, "jobs"); got != kept {
		t.Errorf("jobs serves %q before version 2 ships, want the kept view", got)
	}
	write("program/jobs", Shipped{Version: "2"})
	if got, _ := library.Script(ctx, "jobs"); got != two {
		t.Errorf("jobs serves %q once version 2 ships, want version 2", got)
	}
	for _, name := range []string{"jobs@3", "portfolio"} {
		if _, err := library.Script(ctx, name); !errors.Is(err, ErrNoView) {
			t.Errorf("%s: %v, want ErrNoView", name, err)
		}
	}
	write("program/broken@1", ProgramFiles{View: `export default function (`})
	if _, err := library.Script(ctx, "broken@1"); err == nil || errors.Is(err, ErrNoView) {
		t.Errorf("broken@1: %v, want its compile error", err)
	}
}
