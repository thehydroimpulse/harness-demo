package host_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestProposals lists an open proposal, refuses to settle it without a
// person, accepts it as one, and then lists none.
func TestProposals(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	body, _ := json.Marshal(harness.Proposal{
		Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"new"}`)}}},
		Reason:     "the charter names a fund glud no longer reads",
		Status:     harness.ProposalOpen,
	})
	agent := harness.Person{ID: "seed", Journal: j}
	if _, err := agent.Commit(ctx, time.Now(), harness.Transition{Writes: []harness.Write{
		{ID: "goal/market", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"old"}`)},
		{ID: "proposal/charter", Kind: harness.ProposalKind, Body: body},
	}}); err != nil {
		t.Fatal(err)
	}
	h := host.Proposals{Journal: j}.Handler()
	serve := func(method, path, person string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if person != "" {
			req.Header.Set(host.PersonHeader, person)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	open := func() []host.OpenProposal {
		res := serve(http.MethodGet, "/proposals", "daniel")
		var open []host.OpenProposal
		if err := json.Unmarshal(res.Body.Bytes(), &open); err != nil {
			t.Fatalf("%d %s: %v", res.Code, res.Body, err)
		}
		return open
	}
	if got := open(); len(got) != 1 || got[0].ID != "proposal/charter" || got[0].Proposal.Reason == "" || string(got[0].Current["goal/market"]) != `{"charter":"old"}` {
		t.Fatalf("open %+v, want proposal/charter", got)
	}
	if res := serve(http.MethodPost, "/proposals/accept/proposal/charter", ""); res.Code != http.StatusForbidden {
		t.Fatalf("accept without a person: %d, want 403", res.Code)
	}
	res := serve(http.MethodPost, "/proposals/accept/proposal/charter", "daniel")
	var accepted struct {
		Versions []harness.RecordVersion `json:"versions"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &accepted); res.Code != http.StatusOK || err != nil || !slices.Contains(accepted.Versions, harness.RecordVersion{ID: "goal/market", Version: 2}) {
		t.Fatalf("accept: %d %s, want the versions it wrote, goal/market at 2", res.Code, res.Body)
	}
	goal, err := j.Records(ctx, harness.Query{ID: "goal/market"})
	if err != nil || len(goal) != 1 || goal[0].Person != "daniel" || string(goal[0].Body) != `{"charter":"new"}` {
		t.Fatalf("goal/market %+v, %v: want it written by daniel", goal, err)
	}
	if got := open(); len(got) != 0 {
		t.Fatalf("open %+v after accepting, want none", got)
	}
	if res := serve(http.MethodPost, "/proposals/reject/proposal/charter", "daniel"); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reject a settled proposal: %d, want 422", res.Code)
	}

	// Ann's proposal is hers: daniel neither lists nor settles it, and glud's admins list it at /proposals/all.
	anns, _ := json.Marshal(harness.Proposal{Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/ann", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"x"}`)}}}, Reason: "r", Status: harness.ProposalOpen})
	if _, err := agent.Commit(ctx, time.Now(), harness.Transition{Owner: "ann", Writes: []harness.Write{{ID: "proposal/ann", Kind: harness.ProposalKind, Body: anns}}}); err != nil {
		t.Fatal(err)
	}
	if got := open(); len(got) != 0 {
		t.Errorf("daniel lists %+v, want none of ann's", got)
	}
	if res := serve(http.MethodPost, "/proposals/accept/proposal/ann", "daniel"); res.Code != http.StatusForbidden {
		t.Errorf("daniel accepts ann's proposal: %d, want 403", res.Code)
	}
	var all []host.OpenProposal
	if res := serve(http.MethodGet, "/proposals/all", "admin"); json.Unmarshal(res.Body.Bytes(), &all) != nil || len(all) != 1 || all[0].ID != "proposal/ann" {
		t.Errorf("/proposals/all: %s, want ann's", res.Body)
	}
	if res := serve(http.MethodGet, "/proposals", ""); res.Code != http.StatusForbidden {
		t.Errorf("listing without a person: %d, want 403", res.Code)
	}
}

// TestProposalEdits accepts a proposal with the person's own body in place of
// the proposed one, and refuses a body that is not edits.
func TestProposalEdits(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	body, _ := json.Marshal(harness.Proposal{
		Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"new"}`)}}},
		Reason:     "r",
		Status:     harness.ProposalOpen,
	})
	if _, err := (harness.Person{ID: "seed", Journal: j}).Commit(ctx, time.Now(), harness.Transition{Writes: []harness.Write{
		{ID: "goal/market", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"old"}`)},
		{ID: "proposal/charter", Kind: harness.ProposalKind, Body: body},
	}}); err != nil {
		t.Fatal(err)
	}
	h := host.Proposals{Journal: j}.Handler()
	accept := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/proposals/accept/proposal/charter", strings.NewReader(body))
		req.Header.Set(host.PersonHeader, "daniel")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	if res := accept(`[1]`); res.Code != http.StatusBadRequest {
		t.Fatalf("a body that is not edits: %d, want 400", res.Code)
	}
	if res := accept(`{"edits":{"goal/market":{"charter":"newer"}}}`); res.Code != http.StatusOK {
		t.Fatalf("accept with edits: %d %s", res.Code, res.Body)
	}
	goal, err := j.Records(ctx, harness.Query{ID: "goal/market"})
	if err != nil || len(goal) != 1 || string(goal[0].Body) != `{"charter":"newer"}` {
		t.Fatalf("goal/market %+v, %v: want the person's edit", goal, err)
	}
}

// TestProposalReplies replies on an open proposal and reads the thread back
// from the list.
func TestProposalReplies(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	body, _ := json.Marshal(harness.Proposal{
		Transition: harness.Transition{Writes: []harness.Write{{ID: "goal/market", Kind: harness.GoalKind, Body: json.RawMessage(`{"charter":"new"}`)}}},
		Reason:     "r",
		Status:     harness.ProposalOpen,
	})
	if _, err := (harness.Person{ID: "seed", Journal: j}).Commit(ctx, time.Now(), harness.Transition{Writes: []harness.Write{
		{ID: "proposal/charter", Kind: harness.ProposalKind, Body: body},
	}}); err != nil {
		t.Fatal(err)
	}
	h := host.Proposals{Journal: j}.Handler()
	serve := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(host.PersonHeader, "daniel")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	if res := serve(http.MethodPost, "/proposals/reply/proposal/charter", ``); res.Code != http.StatusBadRequest {
		t.Fatalf("an empty body: %d, want 400", res.Code)
	}
	if res := serve(http.MethodPost, "/proposals/reply/proposal/charter", `{"text":" "}`); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a blank reply: %d, want 422", res.Code)
	}
	if res := serve(http.MethodPost, "/proposals/reply/proposal/charter", `{"text":"Keep SOXL in it"}`); res.Code != http.StatusOK {
		t.Fatalf("reply: %d %s", res.Code, res.Body)
	}
	var open []host.OpenProposal
	if err := json.Unmarshal(serve(http.MethodGet, "/proposals", "").Body.Bytes(), &open); err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || len(open[0].Proposal.Replies) != 1 || open[0].Proposal.Replies[0].Text != "Keep SOXL in it" || open[0].Proposal.Replies[0].By != "daniel" {
		t.Fatalf("open %+v, want the proposal with daniel's reply", open)
	}
}
