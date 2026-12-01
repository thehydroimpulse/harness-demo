package host

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
	"github.com/thehydroimpulse/harness-demo/v8/systems"
)

// OwnSystems keeps each person's trading systems as records they own, for the
// person glud names in PersonHeader: system/<user>/<name>, kind "system",
// holding the system's TypeScript and the dollars behind it. Only the person
// writes one. An agent proposes a new version instead, for them to accept.
//
//   - GET /systems lists the person's systems.
//   - PUT /systems/{name} with { "source", "amount" } compiles the source,
//     reads its settings, and writes it as the person's next version. A
//     source that does not compile is a 400 with a *glud.SystemError as
//     JSON.
type OwnSystems struct {
	Journal harness.Journal
	// Timeout bounds reading a system's settings.
	Timeout time.Duration
}

// OwnSystem is the body of a system record.
type OwnSystem struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	Amount glud.Dec `json:"amount"`
	// Universe is the funds the source reads, from its settings, so a page
	// lists them without running it.
	Universe []glud.Ticker `json:"universe"`
}

// systemName is a system's name: lowercase words joined by hyphens.
var systemName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// maxSource is the longest source OwnSystems keeps, in bytes.
const maxSource = 64 << 10

// SystemID is the record id of user's system name.
func SystemID(user, name string) harness.RecordID {
	return harness.RecordID("system/" + user + "/" + name)
}

func (s OwnSystems) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /systems", func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get(PersonHeader)
		if user == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		kept, err := ownRecords(r.Context(), s.Journal, user, harness.Query{Kind: goals.SystemKind})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if kept == nil {
			kept = []harness.Record{}
		}
		writeJSON(w, http.StatusOK, kept)
	})
	mux.HandleFunc("PUT /systems/{name}", func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get(PersonHeader)
		if user == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		name := r.PathValue("name")
		if len(name) > 40 || !systemName.MatchString(name) {
			http.Error(w, "a system's name is lowercase words joined by hyphens, up to 40 characters", http.StatusBadRequest)
			return
		}
		var in struct {
			Source string `json:"source"`
			Amount string `json:"amount"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSource+1<<10)).Decode(&in); err != nil || in.Source == "" || len(in.Source) > maxSource {
			http.Error(w, "a system needs its source, up to 64 KB", http.StatusBadRequest)
			return
		}
		amount, err := glud.ParseDec(in.Amount)
		if err != nil || amount.Sign() < 0 {
			http.Error(w, "the amount is dollars, zero or more", http.StatusBadRequest)
			return
		}
		kept, err := s.Save(r.Context(), harness.PersonID(user), name, in.Source, amount, time.Now())
		if err != nil {
			refuse(w, err)
			return
		}
		writeJSON(w, http.StatusOK, kept)
	})
	return mux
}

// Save compiles source, reads its settings, and keeps it with amount as
// person's next version of their system name, at now. It returns the record
// it wrote.
func (s OwnSystems) Save(ctx context.Context, person harness.PersonID, name, source string, amount glud.Dec, now time.Time) (harness.Record, error) {
	settings, err := s.settings(ctx, name, source)
	if err != nil {
		return harness.Record{}, err
	}
	body, _ := json.Marshal(OwnSystem{Name: name, Source: source, Amount: amount, Universe: settings.Universe})
	id := SystemID(string(person), name)
	p := harness.Person{ID: person, Journal: s.Journal}
	if _, err := p.Commit(ctx, now, harness.Transition{Owner: person, Writes: []harness.Write{{ID: id, Kind: goals.SystemKind, Body: body}}}); err != nil {
		return harness.Record{}, err
	}
	kept, err := ownRecords(ctx, s.Journal, string(person), harness.Query{ID: id})
	if err != nil || len(kept) != 1 {
		return harness.Record{}, fmt.Errorf("%s was written but could not be read back: %v", id, err)
	}
	return kept[0], nil
}

// settings compiles source and reads its settings, within Timeout.
func (s OwnSystems) settings(ctx context.Context, name, source string) (glud.SystemSettings, error) {
	system, err := systems.Compile(name, source)
	if err != nil {
		return glud.SystemSettings{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	return system.Settings(ctx)
}
