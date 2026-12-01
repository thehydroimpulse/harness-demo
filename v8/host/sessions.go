package host

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// SessionKind is the kind of the record session/<YYYY-MM-DD>, which glud
// writes once a session's closes and risk are built.
const SessionKind harness.Kind = "session"

// Sessions writes a session's record as Person, glud:
// POST /sessions/{day} with day as YYYY-MM-DD. Each post writes a new
// version, an event for the wakes that match it, and returns that version.
type Sessions struct {
	Person harness.Person
}

func (s Sessions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	day, err := time.Parse(time.DateOnly, r.PathValue("day"))
	if err != nil {
		http.Error(w, "the day is YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	body, err := json.Marshal(map[string]string{"day": day.Format(time.DateOnly)})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id := harness.RecordID(fmt.Sprintf("session/%s", day.Format(time.DateOnly)))
	versions, err := s.Person.Commit(r.Context(), time.Now().UTC(), harness.Transition{Writes: []harness.Write{{ID: id, Kind: SessionKind, Body: body}}})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(versions[0])
}
