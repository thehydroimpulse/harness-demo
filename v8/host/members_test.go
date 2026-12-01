package host_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// people serves glud's GET /people with the body it holds.
type people struct{ body string }

func (p *people) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(p.body)), Request: r}, nil
}

// isRetired returns whether the wake sub is retired, and fails when it was
// never kept.
func isRetired(t *testing.T, j harness.Journal, sub harness.RecordID) bool {
	t.Helper()
	records, err := j.Records(context.Background(), harness.Query{ID: sub})
	if err != nil || len(records) != 1 {
		t.Fatalf("%s = %+v, %v", sub, records, err)
	}
	var s harness.Subscription
	if err := json.Unmarshal(records[0].Body, &s); err != nil {
		t.Fatal(err)
	}
	return s.Retired
}

// TestMembersSync keeps a market and a memory goal for each person listed
// once, and retires the goals of people no longer listed and of earlier
// builds.
func TestMembersSync(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	operator := harness.Person{ID: "operator", Journal: j}
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	for _, g := range (goals.Member{User: "x"}).Goals() {
		g.ID = harness.RecordID(strings.TrimSuffix(string(g.ID), "/x"))
		tr, err := g.Transition()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := operator.Commit(ctx, now, tr); err != nil {
			t.Fatal(err)
		}
	}
	glud := &people{body: `[{"user":"u1","name":"Daniel","workspace":"w1","role":"admin"},{"user":"u2","workspace":"w1","role":"reader"},{"user":"u3","workspace":"w1"},{"user":"u3","workspace":"w2"}]`}
	m := host.Members{Person: operator, People: "http://glud/people", Client: &http.Client{Transport: glud}}
	if err := m.Sync(ctx, now); err != nil {
		t.Fatal(err)
	}
	for sub, want := range map[harness.RecordID]bool{
		"sub/goal/market/u1/open":    false,
		"sub/goal/market/u2/close":   false,
		"sub/goal/memory/u1/nightly": false,
		"sub/goal/market/open":       true,
		"sub/goal/memory/nightly":    true,
	} {
		if got := isRetired(t, j, sub); got != want {
			t.Errorf("%s retired = %v, want %v", sub, got, want)
		}
	}
	if records, _ := j.Records(ctx, harness.Query{ID: "goal/market/u3"}); len(records) != 0 {
		t.Errorf("kept a goal for a person in two workspaces: %+v", records)
	}
	glud.body = `[{"user":"u1","name":"Daniel","workspace":"w1","role":"admin"}]`
	if err := m.Sync(ctx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !isRetired(t, j, "sub/goal/market/u2/open") || !isRetired(t, j, "sub/goal/memory/u2/nightly") || isRetired(t, j, "sub/goal/market/u1/open") {
		t.Error("the goal of the person no longer listed is live, or the listed one's is retired")
	}
}
