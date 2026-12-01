package goals_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/compose"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// TestComposeWakes checks that a request a member pins wakes their composer
// once, and no other member's, and that the request it marks done wakes it no
// more.
func TestComposeWakes(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	operator := harness.Person{ID: "operator", Journal: j}
	for _, user := range []string{"u1", "u2"} {
		if err := goals.Keep(ctx, operator, now, goals.Member{User: user}.Compose()); err != nil {
			t.Fatal(err)
		}
	}
	library := &views.Library{Journal: j, Embedded: map[string]string{"jobs": views.Example}}
	composer := compose.Compose{Journal: j, Shelves: map[string]compose.Shelf{"view": views.Shelf{Journal: j, Library: library}}}
	if err := composer.Pin(ctx, "u1", "view", "jobs", "Add a Run all button", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	// The composer stands in for the model: it writes draft 2 and marks
	// each request it woke on done.
	var woke []harness.ScopeID
	r := harness.Runner{Journal: j, Engine: local.Engine{programs.Goal: func(ctx context.Context, run *harness.Run, input json.RawMessage) (json.RawMessage, error) {
		woke = append(woke, run.Scope().ID)
		var wake harness.Batch
		if err := json.Unmarshal(input, &wake); err != nil {
			return nil, err
		}
		writes := []harness.Write{{ID: "draft/u1/view/jobs/2", Kind: compose.DraftKind, Body: json.RawMessage(`{"source":"export default () => null;","from":"1"}`)}}
		for _, e := range wake.Events {
			writes = append(writes, harness.Write{ID: e.ID, Kind: e.Kind, Body: json.RawMessage(`{"kind":"view","name":"jobs","text":"Add a Run all button","status":"done","outcome":"draft 2"}`)})
		}
		_, err := run.Commit(ctx, harness.Transition{Writes: writes})
		return json.RawMessage(`"draft 2"`), err
	}}}
	for i := range 2 {
		if err := r.Tick(ctx, now.Add(time.Duration(2+i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if len(woke) != 1 || !strings.HasPrefix(string(woke[0]), "goal/compose/u1/request/") {
		t.Fatalf("woke %v, want one run of u1's composer", woke)
	}
	drafts, err := composer.Drafts(ctx, "u1", "view", "jobs")
	if err != nil || len(drafts) != 2 || drafts[0].Author != "u1" || drafts[1].Author != "agent" {
		t.Errorf("u1's drafts: %+v %v, want theirs then the composer's", drafts, err)
	}
	requests, _ := composer.Requests(ctx, "u1", "view", "jobs")
	if len(requests) != 1 || requests[0].Status != "done" {
		t.Errorf("u1's requests: %+v", requests)
	}
}
