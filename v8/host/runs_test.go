package host_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestGoalRuns lists each goal wake's run, newest first, with its goal and
// wake, where it stands and its episode's summary, and refuses a bad span.
func TestGoalRuns(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Now()
	open := func(id harness.ScopeID, batch harness.RecordID) {
		t.Helper()
		if err := j.Open(ctx, harness.Scope{ID: id, Batch: batch, Owner: "u1", Program: harness.Program{Name: "goal", Version: "v1"}}); err != nil {
			t.Fatal(err)
		}
	}
	settle := func(id harness.ScopeID, s harness.State) {
		t.Helper()
		if err := j.Lease(ctx, id, "test", now, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := j.Settle(ctx, id, "test", s); err != nil {
			t.Fatal(err)
		}
	}
	open("goal/market/u1/open/time-1", "sub/goal/market/u1/open")
	open("goal/market/u1/close/session-1", "sub/goal/market/u1/close")
	open("eval/suite/case", "")
	reply, _ := json.Marshal(harness.Reply{Usage: harness.Usage{Input: 40}, Cost: 1200})
	if err := j.Append(ctx, "goal/market/u1/open/time-1", harness.Op{Seq: 1, Kind: harness.DialogOp, Digest: "d", Result: reply, Cost: 1200, At: now}); err != nil {
		t.Fatal(err)
	}
	settle("goal/market/u1/open/time-1", harness.Done{Result: json.RawMessage(`{}`)})
	settle("goal/market/u1/close/session-1", harness.Faulted{Reason: "out of grant"})
	if _, err := (harness.Person{ID: "operator", Journal: j}).Commit(ctx, now, harness.Transition{Writes: []harness.Write{{ID: "episode/market/u1/open/time-1", Kind: "episode", Body: json.RawMessage(`{"answer":"Kept the take"}`)}}}); err != nil {
		t.Fatal(err)
	}
	get := func(query string) (*httptest.ResponseRecorder, []host.GoalRun) {
		w := httptest.NewRecorder()
		host.GoalRuns{Journal: j}.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs"+query, nil))
		var runs []host.GoalRun
		_ = json.Unmarshal(w.Body.Bytes(), &runs)
		return w, runs
	}
	w, runs := get("")
	if w.Code != http.StatusOK || len(runs) != 2 {
		t.Fatalf("runs: %d %s", w.Code, w.Body.String())
	}
	if r := runs[0]; r.ID != "goal/market/u1/close/session-1" || r.Goal != "goal/market/u1" || r.Wake != "close" || r.State != "faulted" || r.Reason != "out of grant" || r.Owner != "u1" {
		t.Errorf("newest = %+v", r)
	} else if r.Spend.Dialogs != 0 {
		t.Errorf("newest spend = %+v", r.Spend)
	}
	if r := runs[1]; r.State != "done" || r.Summary != "Kept the take" || r.Wake != "open" || r.OpenedAt.IsZero() || r.Spend.Cost != 1200 || r.Spend.Dialogs != 1 {
		t.Errorf("oldest = %+v", r)
	}
	if w, _ := get("?days=61"); w.Code != http.StatusBadRequest {
		t.Errorf("61 days: %d", w.Code)
	}
	if _, runs := (func() (*httptest.ResponseRecorder, []host.GoalRun) {
		w := httptest.NewRecorder()
		host.GoalRuns{Journal: j, Now: func() time.Time { return now.AddDate(0, 0, 9) }}.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs", nil))
		var runs []host.GoalRun
		_ = json.Unmarshal(w.Body.Bytes(), &runs)
		return w, runs
	})(); len(runs) != 0 {
		t.Errorf("runs older than 7 days: %+v", runs)
	}
}
