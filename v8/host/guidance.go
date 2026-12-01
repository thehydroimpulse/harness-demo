package host

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

// Guidance keeps each person's guidance as records they own, for the person
// glud names in PersonHeader: guidance/<user>/<name>, kind "guidance", advice
// their market agent follows on its wakes until a day. Only the person writes
// one. An agent proposes guidance instead, for them to accept.
//
//   - GET /guidance lists the person's guidance, active and ended, each with
//     the accepted proposal that wrote it and the days the agent followed it.
//   - PUT /guidance/{name} with { "text", "until", "status" } writes it as the
//     person's next version. Ending a piece is writing it with "status":
//     "ended".
type Guidance struct {
	Journal harness.Journal
}

// GuidanceBody is the body of a guidance record.
type GuidanceBody struct {
	Text string `json:"text"`
	// Until is the last day the guidance holds, YYYY-MM-DD, or empty for no
	// end.
	Until  string `json:"until,omitempty"`
	Status string `json:"status"`
}

// The statuses of a piece of guidance.
const (
	GuidanceActive = "active"
	GuidanceEnded  = "ended"
)

// maxGuidance is the longest guidance text, in characters.
const maxGuidance = 600

// guidanceName is a piece of guidance's name: lowercase words joined by
// hyphens.
var guidanceName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// GuidanceID is the record id of user's guidance name.
func GuidanceID(user, name string) harness.RecordID {
	return harness.RecordID("guidance/" + user + "/" + name)
}

// Check returns what is wrong with b, or "".
func (b GuidanceBody) Check() string {
	switch {
	case strings.TrimSpace(b.Text) == "" || utf8.RuneCountInString(b.Text) > maxGuidance:
		return "guidance needs its text, up to 600 characters"
	case b.Until != "" && !isDay(b.Until):
		return "until is a day, YYYY-MM-DD, or empty for no end"
	case b.Status != GuidanceActive && b.Status != GuidanceEnded:
		return `status is "active" or "ended"`
	}
	return ""
}

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// GuidanceEntry is a piece of guidance as GET /guidance lists it: the record,
// the accepted proposal that wrote it if any, and the days the market agent
// followed it.
type GuidanceEntry struct {
	harness.Record
	// Proposal is the accepted proposal that wrote the guidance, or empty
	// when the person wrote it.
	Proposal harness.RecordID `json:"proposal,omitempty"`
	// FollowedDays is how many of the agent's takes list the guidance.
	FollowedDays int `json:"followed_days"`
	// LastRun is the run that kept the latest take listing it.
	LastRun harness.ScopeID `json:"last_run,omitempty"`
}

// Entries returns user's guidance, newest first, each with the proposal that
// wrote it and the days the agent's take listed it.
func (g Guidance) Entries(ctx context.Context, user string) ([]GuidanceEntry, error) {
	kept, err := ownRecords(ctx, g.Journal, user, harness.Query{Kind: goals.GuidanceKind})
	if err != nil {
		return nil, err
	}
	proposals, err := ownRecords(ctx, g.Journal, user, harness.Query{Kind: harness.ProposalKind, Where: json.RawMessage(`{"status":"accepted"}`)})
	if err != nil {
		return nil, err
	}
	days, err := ownRecords(ctx, g.Journal, user, harness.Query{Kind: "day"})
	if err != nil {
		return nil, err
	}
	writer := map[harness.RecordID]harness.RecordID{}
	for _, r := range proposals {
		var p harness.Proposal
		if json.Unmarshal(r.Body, &p) != nil {
			continue
		}
		for _, w := range p.Transition.Writes {
			if w.Kind == goals.GuidanceKind {
				writer[w.ID] = r.ID
			}
		}
	}
	entries := make([]GuidanceEntry, 0, len(kept))
	for _, r := range kept {
		e := GuidanceEntry{Record: r, Proposal: writer[r.ID]}
		var latest time.Time
		for _, d := range days {
			var take struct {
				Guidance []harness.RecordID `json:"guidance"`
			}
			if json.Unmarshal(d.Body, &take) != nil || !slices.Contains(take.Guidance, r.ID) {
				continue
			}
			e.FollowedDays++
			if d.At.After(latest) {
				latest, e.LastRun = d.At, d.Scope
			}
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b GuidanceEntry) int { return b.At.Compare(a.At) })
	return entries, nil
}

func (g Guidance) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /guidance", func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get(PersonHeader)
		if user == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		entries, err := g.Entries(r.Context(), user)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, entries)
	})
	mux.HandleFunc("PUT /guidance/{name}", func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get(PersonHeader)
		if user == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		name := r.PathValue("name")
		if len(name) > 60 || !guidanceName.MatchString(name) {
			http.Error(w, "a piece of guidance's name is lowercase words joined by hyphens, up to 60 characters", http.StatusBadRequest)
			return
		}
		var in GuidanceBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
			http.Error(w, `the body is { "text", "until", "status" }`, http.StatusBadRequest)
			return
		}
		in.Text = strings.TrimSpace(in.Text)
		if reason := in.Check(); reason != "" {
			http.Error(w, reason, http.StatusBadRequest)
			return
		}
		body, _ := json.Marshal(in)
		person := harness.PersonID(user)
		id := GuidanceID(user, name)
		p := harness.Person{ID: person, Journal: g.Journal}
		if _, err := p.Commit(r.Context(), time.Now().UTC(), harness.Transition{Owner: person, Writes: []harness.Write{{ID: id, Kind: goals.GuidanceKind, Body: body}}}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		kept, err := ownRecords(r.Context(), g.Journal, user, harness.Query{ID: id})
		if err != nil || len(kept) != 1 {
			http.Error(w, "the guidance was written but could not be read back", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, kept[0])
	})
	return mux
}
