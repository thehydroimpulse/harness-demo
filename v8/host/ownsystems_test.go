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
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestOwnSystems keeps a person's system as their own record, refuses one that
// does not compile, lists only their own and never lets a run write one.
func TestOwnSystems(t *testing.T) {
	j := &local.Journal{}
	h := host.OwnSystems{Journal: j, Timeout: 10 * time.Second}.Handler()
	call := func(method, path, person, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if person != "" {
			r.Header.Set(host.PersonHeader, person)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const source = `export const universe = ["QQQ", "BIL"];
export default (at) => (at.close("QQQ") > at.sma("QQQ", 200) ? { QQQ: 1 } : { BIL: 1 });`
	body, _ := json.Marshal(map[string]string{"source": source, "amount": "25000"})

	if w := call(http.MethodPut, "/systems/trend", "", string(body)); w.Code != http.StatusForbidden {
		t.Errorf("without a person: %d, want 403", w.Code)
	}
	if w := call(http.MethodPut, "/systems/Not_A_Name", "u1", string(body)); w.Code != http.StatusBadRequest {
		t.Errorf("a bad name: %d, want 400", w.Code)
	}
	broken, _ := json.Marshal(map[string]string{"source": "export const universe = [", "amount": "1"})
	if w := call(http.MethodPut, "/systems/trend", "u1", string(broken)); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "message") {
		t.Errorf("a source that does not compile: %d %s, want 400 with the system's error", w.Code, w.Body)
	}

	w := call(http.MethodPut, "/systems/trend", "u1", string(body))
	var kept harness.Record
	if err := json.Unmarshal(w.Body.Bytes(), &kept); w.Code != http.StatusOK || err != nil || kept.ID != "system/u1/trend" || kept.Owner != "u1" || kept.Kind != goals.SystemKind {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	var sys host.OwnSystem
	if err := json.Unmarshal(kept.Body, &sys); err != nil || sys.Source != source || sys.Amount.String() != "25000" || len(sys.Universe) != 2 {
		t.Errorf("kept %s, want the source, the amount and its two funds", kept.Body)
	}

	if _, err := (harness.Person{ID: "u2", Journal: j}).Commit(context.Background(), time.Now(), harness.Transition{Owner: "u2",
		Writes: []harness.Write{{ID: "system/u2/other", Kind: goals.SystemKind, Body: kept.Body}}}); err != nil {
		t.Fatal(err)
	}
	var mine []harness.Record
	if w := call(http.MethodGet, "/systems", "u1", ""); json.Unmarshal(w.Body.Bytes(), &mine) != nil || len(mine) != 1 || mine[0].ID != "system/u1/trend" {
		t.Errorf("u1's systems: %s, want only system/u1/trend", w.Body)
	}
	if !slices.Contains(goals.PersonKinds, goals.SystemKind) {
		t.Errorf("PersonKinds %v leave system to runs", goals.PersonKinds)
	}
}
