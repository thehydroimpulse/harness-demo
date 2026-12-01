package goals_test

import (
	"context"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

var daniel = goals.Member{User: "2mJv3Dw0yX9hY5nKp6tQe1aBcDf", Name: "Daniel"}

// latest returns the latest version of id.
func latest(t *testing.T, j harness.Journal, id harness.RecordID) harness.Record {
	t.Helper()
	records, err := j.Records(context.Background(), harness.Query{ID: id})
	if err != nil || len(records) != 1 {
		t.Fatalf("%s = %+v, %v", id, records, err)
	}
	return records[0]
}

// TestKeep checks that Keep writes a goal and its wakes once, and writes
// again only when the goal changes.
func TestKeep(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	operator := harness.Person{ID: "operator", Journal: j}
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	for range 2 {
		for _, g := range daniel.Goals() {
			if err := goals.Keep(ctx, operator, now, g); err != nil {
				t.Fatal(err)
			}
		}
	}
	market, memory := daniel.GoalID(), daniel.Memory().ID
	for _, id := range []harness.RecordID{market, memory, "sub/" + market + "/open", "sub/" + market + "/close", "sub/" + memory + "/nightly"} {
		if r := latest(t, j, id); r.Version != 1 || r.Person != "operator" {
			t.Errorf("%s = %+v", id, r)
		}
	}
	changed := daniel.Market()
	changed.Grant = 1_000_000
	if err := goals.Keep(ctx, operator, now.Add(time.Hour), changed); err != nil {
		t.Fatal(err)
	}
	if r := latest(t, j, market); r.Version != 2 {
		t.Errorf("%s after a change = %+v", market, r)
	}
}

// TestKeepPersonGoal checks that Keep leaves a goal a person wrote since, as
// when they accepted a proposal.
func TestKeepPersonGoal(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	operator := harness.Person{ID: "operator", Journal: j}
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	if err := goals.Keep(ctx, operator, now, daniel.Market()); err != nil {
		t.Fatal(err)
	}
	theirs := daniel.Market()
	theirs.Charter = "Watch only KMLM."
	tr, err := theirs.Transition()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (harness.Person{ID: "daniel", Journal: j}).Commit(ctx, now, tr); err != nil {
		t.Fatal(err)
	}
	if err := goals.Keep(ctx, operator, now.Add(time.Hour), daniel.Market()); err != nil {
		t.Fatal(err)
	}
	if r := latest(t, j, daniel.GoalID()); r.Person != "daniel" {
		t.Errorf("Keep wrote over the person's goal: %+v", r)
	}
}

// TestRetire checks that Retire stops a goal's wakes once, and that Keep
// starts them again.
func TestRetire(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	operator := harness.Person{ID: "operator", Journal: j}
	now := time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC)
	g := daniel.Market()
	if err := goals.Keep(ctx, operator, now, g); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := goals.Retire(ctx, operator, now, g); err != nil {
			t.Fatal(err)
		}
	}
	open := "sub/" + g.ID + "/open"
	if r := latest(t, j, open); r.Version != 2 {
		t.Errorf("%s after retiring twice = %+v", open, r)
	}
	if err := goals.Keep(ctx, operator, now, g); err != nil {
		t.Fatal(err)
	}
	if r := latest(t, j, open); r.Version != 3 {
		t.Errorf("%s after keeping again = %+v", open, r)
	}
}

func TestMemberGoals(t *testing.T) {
	for _, g := range daniel.Goals() {
		if g.Owner != harness.PersonID(daniel.User) {
			t.Errorf("%s has owner %q", g.ID, g.Owner)
		}
	}
	for id, want := range map[harness.RecordID]bool{
		"goal/market":    true,
		"goal/market/u1": true,
		"goal/memory":    true,
		"goal/memory/u1": true,
		"goal/qqq":       false,
	} {
		if got := goals.IsMemberGoal(id); got != want {
			t.Errorf("IsMemberGoal(%s) = %v, want %v", id, got, want)
		}
	}
}
