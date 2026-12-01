package host_test

import (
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
)

// TestGuidance writes a person's guidance, ends it, and lists it for that
// person alone, and refuses a body that is not guidance.
func TestGuidance(t *testing.T) {
	j := &local.Journal{}
	h := host.Guidance{Journal: j}.Handler()
	serve := func(method, path, person, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if person != "" {
			req.Header.Set(host.PersonHeader, person)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	list := func(person string) []harness.Record {
		var kept []harness.Record
		if err := json.Unmarshal(serve(http.MethodGet, "/guidance", person, "").Body.Bytes(), &kept); err != nil {
			t.Fatal(err)
		}
		return kept
	}
	if res := serve(http.MethodPut, "/guidance/hold-smh", "", `{"text":"Hold SMH","status":"active"}`); res.Code != http.StatusForbidden {
		t.Fatalf("without a person: %d, want 403", res.Code)
	}
	for _, body := range []string{`{"text":" ","status":"active"}`, `{"text":"Hold SMH","until":"Friday","status":"active"}`, `{"text":"Hold SMH","status":"maybe"}`, `[1]`} {
		if res := serve(http.MethodPut, "/guidance/hold-smh", "dev", body); res.Code != http.StatusBadRequest {
			t.Errorf("PUT %s: %d, want 400", body, res.Code)
		}
	}
	if res := serve(http.MethodPut, "/guidance/Hold_SMH", "dev", `{"text":"Hold SMH","status":"active"}`); res.Code != http.StatusBadRequest {
		t.Errorf("a name that is not lowercase words: %d, want 400", res.Code)
	}
	if res := serve(http.MethodPut, "/guidance/hold-smh", "dev", `{"text":" Hold SMH through CPI. ","until":"2026-12-04","status":"active"}`); res.Code != http.StatusOK {
		t.Fatalf("write: %d %s", res.Code, res.Body)
	}
	if res := serve(http.MethodPut, "/guidance/hold-smh", "dev", `{"text":"Hold SMH through CPI.","until":"2026-12-04","status":"ended"}`); res.Code != http.StatusOK {
		t.Fatalf("end: %d %s", res.Code, res.Body)
	}
	kept := list("dev")
	var body host.GuidanceBody
	if len(kept) != 1 || kept[0].ID != "guidance/dev/hold-smh" || kept[0].Version != 2 || kept[0].Owner != "dev" || json.Unmarshal(kept[0].Body, &body) != nil || body.Text != "Hold SMH through CPI." || body.Status != host.GuidanceEnded {
		t.Fatalf("dev's guidance = %+v", kept)
	}
	if other := list("ann"); len(other) != 0 {
		t.Errorf("ann sees %+v", other)
	}
}

// TestGuidanceEntries names the accepted proposal that wrote a piece of
// guidance, and counts the days whose take lists it with the run that kept
// the latest.
func TestGuidanceEntries(t *testing.T) {
	ctx := t.Context()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	dev := harness.Person{ID: "dev", Journal: j}
	body, _ := json.Marshal(harness.Proposal{Transition: harness.Transition{Writes: []harness.Write{{ID: "guidance/dev/hold-smh", Kind: goals.GuidanceKind, Body: json.RawMessage(`{"text":"Hold SMH","status":"active"}`)}}}, Reason: "r", Status: harness.ProposalOpen})
	if _, err := dev.Commit(ctx, now, harness.Transition{Owner: "dev", Writes: []harness.Write{{ID: "proposal/hold-smh", Kind: harness.ProposalKind, Body: body}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.AcceptProposal(ctx, now, "proposal/hold-smh", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := dev.Commit(ctx, now, harness.Transition{Owner: "dev", Writes: []harness.Write{{ID: "guidance/dev/mine", Kind: goals.GuidanceKind, Body: json.RawMessage(`{"text":"Mine","status":"active"}`)}}}); err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2026-12-01", "2026-12-02"} {
		scope := harness.ScopeID("goal/market/dev/close/" + day)
		if err := j.Open(ctx, harness.Scope{ID: scope, Program: harness.Program{Name: "goal", Version: "v1"}, Owner: "dev"}); err != nil {
			t.Fatal(err)
		}
		take := json.RawMessage(`{"headline":"h","guidance":["guidance/dev/hold-smh"]}`)
		if _, err := j.Commit(ctx, scope, harness.Op{Seq: 1, Kind: harness.CommitOp, Digest: "d", At: now.Add(time.Duration(i) * 24 * time.Hour)}, harness.Transition{Writes: []harness.Write{{ID: harness.RecordID("day/dev/" + day), Kind: "day", Body: take}}}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := host.Guidance{Journal: j}.Entries(ctx, "dev")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[harness.RecordID]host.GuidanceEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	if e := byID["guidance/dev/hold-smh"]; e.Proposal != "proposal/hold-smh" || e.FollowedDays != 2 || e.LastRun != "goal/market/dev/close/2026-12-02" {
		t.Errorf("accepted guidance = %+v", e)
	}
	if e := byID["guidance/dev/mine"]; e.Proposal != "" || e.FollowedDays != 0 || e.LastRun != "" {
		t.Errorf("the person's own guidance = %+v", e)
	}
}
