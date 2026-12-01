package host_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// TestSessions checks that each post writes the next version of the
// session's record as glud, and that a day that is not a date is refused.
func TestSessions(t *testing.T) {
	j := &local.Journal{}
	mux := http.NewServeMux()
	mux.Handle("POST /sessions/{day}", host.Sessions{Person: harness.Person{ID: "glud", Journal: j}})
	for want := 1; want <= 2; want++ {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/sessions/2026-11-30", nil))
		var got harness.RecordVersion
		if err := json.NewDecoder(w.Body).Decode(&got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("post %d: %d %v", want, w.Code, err)
		}
		if got != (harness.RecordVersion{ID: "session/2026-11-30", Version: want}) {
			t.Errorf("post %d wrote %+v", want, got)
		}
	}
	records, err := j.Records(t.Context(), harness.Query{ID: "session/2026-11-30"})
	if err != nil || len(records) != 1 || records[0].Kind != host.SessionKind || records[0].Person != "glud" || string(records[0].Body) != `{"day":"2026-11-30"}` {
		t.Errorf("records %+v, %v", records, err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/sessions/today", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("a day that is not a date got %d", w.Code)
	}
}
