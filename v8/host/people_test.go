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

// TestPeopleForgetsAPerson deletes the records a person owns and keeps
// another person's.
func TestPeopleForgetsAPerson(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	for _, who := range []harness.PersonID{"u1", "u2"} {
		p := harness.Person{ID: who, Journal: j}
		if _, err := p.Commit(ctx, now, harness.Transition{Owner: who, Writes: []harness.Write{{ID: harness.RecordID("note/" + who + "/sizing"), Kind: "note", Body: json.RawMessage(`"half size before FOMC"`)}}}); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("DELETE /people/{user}", host.People{Journal: j})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/people/u1", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("forget %d %s", w.Code, w.Body.String())
	}
	for who, want := range map[string]int{"u1": 0, "u2": 1} {
		kept, err := j.Records(ctx, harness.Query{ID: harness.RecordID("note/" + who + "/sizing")})
		if err != nil || len(kept) != want {
			t.Errorf("%s's notes %v %v, want %d", who, kept, err, want)
		}
	}
}
