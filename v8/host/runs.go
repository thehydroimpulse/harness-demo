package host

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// GoalRuns lists the runs of every goal's wakes, the newest first, for the
// admin's list of what the agents did: GET /runs?days=N, the runs opened in
// the last N days, 7 when unset and at most 60. Each names its goal and wake,
// the person it serves, when it opened, where it stands and, once it kept
// one, its episode's summary of what it did, and what its model calls cost.
// GET /runs/{id...} reads one run.
type GoalRuns struct {
	Journal harness.Journal
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// GoalRun is one wake's run as GoalRuns lists it.
type GoalRun struct {
	ID       harness.ScopeID  `json:"id"`
	Goal     string           `json:"goal"`
	Wake     string           `json:"wake"`
	Owner    harness.PersonID `json:"owner,omitempty"`
	OpenedAt time.Time        `json:"opened_at"`
	State    string           `json:"state"`
	Reason   string           `json:"reason,omitempty"`
	Summary  string           `json:"summary,omitempty"`
	Spend    harness.Spend    `json:"spend"`
}

func (g GoalRuns) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	days := 7
	if q := r.URL.Query().Get("days"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > 60 {
			http.Error(w, "days is 1 to 60", http.StatusBadRequest)
			return
		}
		days = n
	}
	now := time.Now
	if g.Now != nil {
		now = g.Now
	}
	since := now().AddDate(0, 0, -days)
	scopes, err := g.Journal.Runs(r.Context(), "goal", since)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	spend, err := g.Journal.RunSpend(r.Context(), "goal", since)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	runs := make([]GoalRun, 0, len(scopes))
	for _, s := range scopes {
		run := GoalRun{ID: s.ID, Owner: s.Owner, OpenedAt: s.OpenedAt, Spend: spend[s.ID]}
		// A wake's run is <goal>/<wake>/<first event>, and its batch is
		// sub/<goal>/<wake>.
		if sub := strings.TrimPrefix(string(s.Batch), "sub/"); sub != string(s.Batch) {
			if i := strings.LastIndex(sub, "/"); i > 0 {
				run.Goal, run.Wake = sub[:i], sub[i+1:]
			}
		}
		switch st := s.State.(type) {
		case harness.Runnable:
			run.State = "runnable"
		case harness.Parked:
			run.State = "parked"
		case harness.Done:
			run.State = "done"
		case harness.Faulted:
			run.State, run.Reason = "faulted", st.Reason
		}
		if run.State == "done" {
			episodes, err := g.Journal.Records(r.Context(), harness.Query{ID: harness.RecordID("episode/" + strings.TrimPrefix(string(s.ID), "goal/"))})
			if err == nil && len(episodes) == 1 {
				var body struct {
					Text string `json:"answer"`
				}
				_ = json.Unmarshal(episodes[0].Body, &body)
				run.Summary = body.Text
			}
		}
		runs = append(runs, run)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(runs)
}
