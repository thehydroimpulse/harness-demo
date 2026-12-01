package host

import (
	"net/http"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// People deletes what the harness keeps for a person whose glud account is
// deleted: DELETE /people/{user} forgets the records and runs they own, and
// returns 204. Their goals stop at the next sync with glud, which no longer
// lists them. Only glud reaches the host, so the route trusts its caller.
type People struct {
	Journal harness.Journal
}

func (p People) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := r.PathValue("user")
	if user == "" {
		http.Error(w, "no person", http.StatusBadRequest)
		return
	}
	if err := p.Journal.ForgetPerson(r.Context(), harness.PersonID(user)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
