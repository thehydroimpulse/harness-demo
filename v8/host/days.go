package host

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// Days serves the takes a person's market goal kept, day/<user>/<YYYY-MM-DD>,
// for the person glud names in PersonHeader:
//
//   - GET /days lists the dates with a take, newest first.
//   - GET /days/latest returns the newest take, or null before the first.
//   - GET /days/{date} returns the take kept for date, or 404.
type Days struct {
	Journal harness.Journal
}

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (d Days) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := r.Header.Get(PersonHeader)
	if user == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	date := r.PathValue("date")
	if date != "" && date != "latest" && !datePattern.MatchString(date) {
		http.Error(w, "invalid date", http.StatusBadRequest)
		return
	}
	prefix := "day/" + user + "/"
	kept, err := ownRecords(r.Context(), d.Journal, user, harness.Query{Prefix: prefix})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var out any
	switch date {
	case "":
		// Records come in id order, so the dates come oldest first.
		dates := make([]string, 0, len(kept))
		for i := len(kept) - 1; i >= 0; i-- {
			dates = append(dates, strings.TrimPrefix(string(kept[i].ID), prefix))
		}
		out = dates
	case "latest":
		var latest *harness.Record
		if len(kept) > 0 {
			latest = &kept[len(kept)-1]
		}
		out = latest
	default:
		var found *harness.Record
		for i := range kept {
			if string(kept[i].ID) == prefix+date {
				found = &kept[i]
			}
		}
		if found == nil {
			http.Error(w, "no take for "+date, http.StatusNotFound)
			return
		}
		out = found
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// Choices keeps what a person chose on the decision of a day's take, for the
// person glud names in PersonHeader, as choice/<user>/<YYYY-MM-DD>, kind
// "choice", the person's own record. Its body holds the choice, "done" when
// they acted on the decision and "aside" when they set it aside, and the
// decision it is about, so the market goal reads both on a later day.
//
//   - GET /days/{date}/choice returns the record, or null before a choice.
//   - POST /days/{date}/choice with { "choice": "done" | "aside" } writes it
//     and returns the record. A day with no take, or a take with no
//     decision, is 404.
type Choices struct {
	Journal harness.Journal
}

// choice is the body of a choice record.
type choice struct {
	Choice   string          `json:"choice"`
	Decision json.RawMessage `json:"decision"`
}

func (c Choices) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := r.Header.Get(PersonHeader)
	if user == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	date := r.PathValue("date")
	if !datePattern.MatchString(date) {
		http.Error(w, "invalid date", http.StatusBadRequest)
		return
	}
	id := harness.RecordID("choice/" + user + "/" + date)
	if r.Method == http.MethodPost {
		var in struct {
			Choice string `json:"choice"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in) != nil || (in.Choice != "done" && in.Choice != "aside") {
			http.Error(w, `choice is "done" or "aside"`, http.StatusBadRequest)
			return
		}
		takes, err := ownRecords(r.Context(), c.Journal, user, harness.Query{ID: harness.RecordID("day/" + user + "/" + date)})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var take struct {
			Decision json.RawMessage `json:"decision"`
		}
		if len(takes) == 1 {
			_ = json.Unmarshal(takes[0].Body, &take)
		}
		if len(take.Decision) == 0 || string(take.Decision) == "null" {
			http.Error(w, "no decision on "+date, http.StatusNotFound)
			return
		}
		body, _ := json.Marshal(choice{Choice: in.Choice, Decision: take.Decision})
		person := harness.Person{ID: harness.PersonID(user), Journal: c.Journal}
		if _, err := person.Commit(r.Context(), time.Now(), harness.Transition{Owner: harness.PersonID(user), Writes: []harness.Write{{ID: id, Kind: "choice", Body: body}}}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	kept, err := ownRecords(r.Context(), c.Journal, user, harness.Query{ID: id})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var out *harness.Record
	if len(kept) == 1 {
		out = &kept[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// ownRecords is the records q selects that user owns. A record's id names a
// person, but any run may write a new id. The owner decides whose it is, so a
// day/<user>/... record that another person's agent wrote is never shown to
// user.
func ownRecords(ctx context.Context, j harness.Journal, user string, q harness.Query) ([]harness.Record, error) {
	kept, err := j.Records(ctx, q)
	return slices.DeleteFunc(kept, func(r harness.Record) bool { return r.Owner != harness.PersonID(user) }), err
}
