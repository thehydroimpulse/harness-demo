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

// TestRecords serves a record's latest version with its refs, and 404 for an
// id with no record.
func TestRecords(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	person := harness.Person{ID: "operator", Journal: j}
	now := time.Now()
	for _, body := range []string{`{"text":"first"}`, `{"text":"second"}`} {
		if _, err := person.Commit(ctx, now, harness.Transition{Writes: []harness.Write{{ID: "note/a", Kind: "note", Body: json.RawMessage(body)}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := person.Commit(ctx, now, harness.Transition{
		Writes: []harness.Write{{ID: "choice/b", Kind: "choice", Body: json.RawMessage(`{}`)}},
		Refs:   []harness.Ref{{From: "choice/b", To: harness.RecordVersion{ID: "note/a", Version: 2}, Label: "rests on"}},
	}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /records/{id...}", host.Records{Journal: j})
	get := func(path string) (*httptest.ResponseRecorder, host.KeptRecord) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var kept host.KeptRecord
		_ = json.Unmarshal(w.Body.Bytes(), &kept)
		return w, kept
	}
	w, kept := get("/records/note/a")
	if w.Code != http.StatusOK || kept.Version != 2 || kept.Kind != "note" || string(kept.Body) != `{"text":"second"}` || kept.Refs == nil || len(kept.Refs) != 0 {
		t.Errorf("note/a: %d %s", w.Code, w.Body.String())
	}
	w, kept = get("/records/choice/b")
	if w.Code != http.StatusOK || len(kept.Refs) != 1 || kept.Refs[0].To.ID != "note/a" || kept.Refs[0].Label != "rests on" {
		t.Errorf("choice/b: %d %s", w.Code, w.Body.String())
	}
	if w, _ := get("/records/note/none"); w.Code != http.StatusNotFound {
		t.Errorf("missing: %d", w.Code)
	}
}
