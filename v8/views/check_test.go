package views

import (
	"encoding/json"
	"testing"

	"github.com/thehydroimpulse/harness-demo/v8/compose"
)

func tree(t *testing.T, raw string) Drawing {
	t.Helper()
	var d Drawing
	if err := json.Unmarshal([]byte(`{"tree":`+raw+`}`), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestCheck(t *testing.T) {
	live := tree(t, `[{"type":"Page","props":{},"children":[{"type":"Text","props":{},"children":["Jobs"]}]}]`)
	draft := tree(t, `[{"type":"Page","props":{},"children":[{"type":"Text","props":{"tone":"strong"},"children":["Jobs"]},{"type":"div","props":{},"children":[]}]}]`)
	check := NewCheck(draft, live)
	if check.IsPassing() || len(check.Unknown) != 1 || check.Unknown[0] != "div" {
		t.Errorf("unknown parts: %+v", check)
	}
	want := []compose.Change{{Line: "  Text"}, {Line: `  Text tone="strong"`, IsAdded: true}, {Line: "  div", IsAdded: true}}
	if len(check.Changes) != len(want) {
		t.Fatalf("changes %+v, want %+v", check.Changes, want)
	}
	for i := range want {
		if check.Changes[i] != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, check.Changes[i], want[i])
		}
	}
	thrown := tree(t, `[{"type":"ErrorState","props":{"title":"This view failed to draw","detail":"no rows"},"children":[]}]`)
	if c := NewCheck(thrown, live); c.Failed != "no rows" || c.IsPassing() {
		t.Errorf("a part that threw: %+v", c)
	}
	if c := NewCheck(live, live); !c.IsPassing() || len(c.Changes) != 0 {
		t.Errorf("live against itself: %+v", c)
	}
}
