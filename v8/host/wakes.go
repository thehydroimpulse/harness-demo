package host

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

// Wakes wakes the market goal of the person glud names in PersonHeader now,
// outside its schedule: POST /wakes writes wake/<user>/<time>, kind "wake",
// as that person, which the goal's "now" wake matches. It returns the
// record's version, or 404 when the person has no market goal.
type Wakes struct {
	Journal harness.Journal
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

func (k Wakes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := r.Header.Get(PersonHeader)
	if user == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	member := goals.Member{User: user}
	kept, err := k.Journal.Records(r.Context(), harness.Query{ID: member.GoalID()})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(kept) == 0 {
		http.Error(w, "no market goal for this person", http.StatusNotFound)
		return
	}
	now := time.Now
	if k.Now != nil {
		now = k.Now
	}
	at := now().UTC()
	person := harness.Person{ID: harness.PersonID(user), Journal: k.Journal}
	versions, err := person.Commit(r.Context(), at, harness.Transition{Writes: []harness.Write{member.WakeRequest(at)}})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(versions[0])
}
