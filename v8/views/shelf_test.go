package views

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
)

// drawer draws a view as one Text of its source, and fails one that
// mentions "throw".
type drawer struct{}

func (drawer) Render(_ context.Context, _ harness.PersonID, _, source string) (Drawing, error) {
	if strings.Contains(source, "throw") {
		return Drawing{Failed: "it threw"}, nil
	}
	words, _ := json.Marshal(source)
	return Drawing{Tree: []json.RawMessage{json.RawMessage(`{"type":"Text","props":{},"children":[` + string(words) + `]}`)}}, nil
}

func TestShelf(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	const live = `export default function Jobs() { return "live"; }`
	shelf := Shelf{Journal: j, Library: &Library{Journal: j, Embedded: map[string]string{"jobs": live}}, Renderer: drawer{}}
	two := `export default function Jobs() { return "two"; }`
	check, err := shelf.Check(ctx, "u1", "jobs", two)
	if err != nil || !check.IsPassing() || len(check.Changes) != 2 {
		t.Fatalf("check two: %+v %v, want a pass that changes the words", check, err)
	}
	if check, _ := shelf.Check(ctx, "u1", "jobs", `throw`); check.Failed != "it threw" {
		t.Errorf("check a view that throws: %+v", check)
	}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	for _, want := range []string{"1", "2"} {
		if v, err := shelf.Ship(ctx, "u1", "jobs", two, now); err != nil || v != want {
			t.Fatalf("ship: %q %v, want version %s", v, err, want)
		}
	}
	if src, err := shelf.Live(ctx, "u2", "jobs"); err != nil || src.Text != two || src.Version != "2" {
		t.Errorf("live after the ships: %+v %v", src, err)
	}
	if err := shelf.Compile("jobs", "export default function ("); err == nil {
		t.Error("a broken view compiles")
	}
}
