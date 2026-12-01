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
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestDays serves the person's own latest take, and null before the first,
// a take by date, and the dates with a take, newest first.
func TestDays(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	writer := harness.Person{ID: "operator", Journal: j}
	// u2's agent also wrote a take under u1's id, and a shared record sits
	// there too: neither is u1's, so u1 never sees them.
	for id, owner := range map[harness.RecordID]harness.PersonID{"day/u1/2026-11-30": "u1", "day/u1/2026-12-01": "u1", "day/u2/2026-12-02": "u2",
		"day/u1/2026-12-03": "u2", "day/u1/2026-12-04": ""} {
		if _, err := writer.Commit(ctx, now, harness.Transition{Owner: owner, Writes: []harness.Write{{ID: id, Kind: "day", Body: json.RawMessage(`{"headline":"x"}`)}}}); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("GET /days", host.Days{Journal: j})
	mux.Handle("GET /days/{date}", host.Days{Journal: j})
	get := func(path, person string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set(host.PersonHeader, person)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := get("/days", "u1"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `["2026-12-01","2026-11-30"]` {
		t.Errorf("dates: %d %s", w.Code, w.Body.String())
	}
	if w := get("/days/2026-11-30", "u1"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"day/u1/2026-11-30"`) {
		t.Errorf("by date: %d %s", w.Code, w.Body.String())
	}
	for _, date := range []string{"2026-12-02", "2026-12-03", "2026-12-04"} {
		if w := get("/days/"+date, "u1"); w.Code != http.StatusNotFound {
			t.Errorf("a take u1 does not own on %s: %d", date, w.Code)
		}
	}
	if w := get("/days/soon", "u1"); w.Code != http.StatusBadRequest {
		t.Errorf("a bad date: %d", w.Code)
	}
	read := func(person string) (int, string) {
		r := httptest.NewRequest(http.MethodGet, "/days/latest", nil)
		if person != "" {
			r.Header.Set(host.PersonHeader, person)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var got *harness.Record
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if got == nil {
			return w.Code, ""
		}
		return w.Code, string(got.ID)
	}
	for person, want := range map[string]string{"u1": "day/u1/2026-12-01", "u2": "day/u2/2026-12-02", "u3": ""} {
		if code, id := read(person); code != http.StatusOK || id != want {
			t.Errorf("%s: %d %s, want %s", person, code, id, want)
		}
	}
	if code, _ := read(""); code != http.StatusForbidden {
		t.Errorf("no person: %d", code)
	}
}

// TestChoices keeps a person's choice on a take's decision as their own
// record, with the decision it is about, and refuses a day with no decision.
func TestChoices(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	writer := harness.Person{ID: "operator", Journal: j}
	takes := map[harness.RecordID]string{
		"day/u1/2026-12-01": `{"headline":"x","decision":{"symphony":"kmlm","action":"cash"}}`,
		"day/u1/2026-11-30": `{"headline":"x","decision":null}`,
	}
	for id, body := range takes {
		if _, err := writer.Commit(ctx, now, harness.Transition{Owner: "u1", Writes: []harness.Write{{ID: id, Kind: "day", Body: json.RawMessage(body)}}}); err != nil {
			t.Fatal(err)
		}
	}
	// A take u2's agent wrote under u1's id is not u1's to act on.
	if _, err := writer.Commit(ctx, now, harness.Transition{Owner: "u2", Writes: []harness.Write{{ID: "day/u1/2026-12-02", Kind: "day",
		Body: json.RawMessage(`{"headline":"x","decision":{"symphony":"kmlm","action":"cash"}}`)}}}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /days/{date}/choice", host.Choices{Journal: j})
	mux.Handle("POST /days/{date}/choice", host.Choices{Journal: j})
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set(host.PersonHeader, "u1")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := call(http.MethodGet, "/days/2026-12-01/choice", ""); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "null" {
		t.Errorf("before a choice: %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/days/2026-12-01/choice", `{"choice":"maybe"}`); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown choice: %d", w.Code)
	}
	if w := call(http.MethodPost, "/days/2026-11-30/choice", `{"choice":"done"}`); w.Code != http.StatusNotFound {
		t.Errorf("a take with no decision: %d", w.Code)
	}
	if w := call(http.MethodPost, "/days/2026-12-02/choice", `{"choice":"done"}`); w.Code != http.StatusNotFound {
		t.Errorf("a choice on another person's take: %d", w.Code)
	}
	if w := call(http.MethodPost, "/days/2026-12-01/choice", `{"choice":"aside"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"choice":"aside"`) || !strings.Contains(w.Body.String(), `"symphony":"kmlm"`) {
		t.Errorf("aside: %d %s", w.Code, w.Body.String())
	}
	call(http.MethodPost, "/days/2026-12-01/choice", `{"choice":"done"}`)
	got, err := j.Records(ctx, harness.Query{ID: "choice/u1/2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Owner != "u1" || got[0].Person != "u1" || got[0].Version != 2 || !strings.Contains(string(got[0].Body), `"choice":"done"`) {
		t.Errorf("choice record = %+v", got)
	}
}
