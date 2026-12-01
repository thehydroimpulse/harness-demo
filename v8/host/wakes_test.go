package host_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/host"
	"github.com/thehydroimpulse/harness-demo/v8/programs"
)

// TestWakes checks that POST /wakes wakes the caller's market goal at once,
// and no one else's, and refuses a person with no goal.
func TestWakes(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 2, 30, 0, 0, time.UTC)
	operator := harness.Person{ID: "operator", Journal: j}
	for _, user := range []string{"u1", "u2"} {
		if err := goals.Keep(ctx, operator, now.Add(-time.Hour), goals.Member{User: user}.Market()); err != nil {
			t.Fatal(err)
		}
	}
	handler := host.Wakes{Journal: j, Now: func() time.Time { return now }}
	post := func(user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/wakes", nil)
		r.Header.Set(host.PersonHeader, user)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	w := post("u1")
	var got harness.RecordVersion
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil || w.Code != http.StatusAccepted || !strings.HasPrefix(string(got.ID), "wake/u1/") {
		t.Fatalf("POST /wakes = %d %+v %v", w.Code, got, err)
	}
	if code := post("u3").Code; code != http.StatusNotFound {
		t.Errorf("a person with no goal got %d", code)
	}
	if code := post("").Code; code != http.StatusForbidden {
		t.Errorf("no person got %d", code)
	}

	var woke []harness.ScopeID
	r := harness.Runner{Journal: j, Engine: local.Engine{programs.Goal: func(_ context.Context, run *harness.Run, _ json.RawMessage) (json.RawMessage, error) {
		woke = append(woke, run.Scope().ID)
		return json.RawMessage(`"read"`), nil
	}}}
	if err := r.Tick(ctx, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if len(woke) != 1 || !strings.HasPrefix(string(woke[0]), "goal/market/u1/now/") {
		t.Errorf("woke %v, want one run of u1's now wake", woke)
	}
}
