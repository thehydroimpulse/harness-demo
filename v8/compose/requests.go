package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// RequestKind is the kind of a request record.
const RequestKind harness.Kind = "request"

// Request is a change a person pins to something they can draft, kept as
// request/<person>/<kind>/<name>/<id>. Their composer writes a draft version
// that meets it and marks it done.
type Request struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Text   string `json:"text"`
	Status string `json:"status"` // open, or done once an agent acted on it
	// Outcome is what the agent did, such as the version it wrote.
	Outcome string `json:"outcome,omitempty"`
}

// KeptRequest is a request with its record's id and when it was last written.
type KeptRequest struct {
	ID harness.RecordID `json:"id"`
	Request
	At time.Time `json:"at"`
}

// maxRequest is the longest request, in bytes.
const maxRequest = 2000

// RequestPrefix starts the id of every request person pins to name.
func RequestPrefix(person harness.PersonID, kind, name string) string {
	return fmt.Sprintf("request/%s/%s/%s/", person, kind, name)
}

// Pin keeps text as person's open request on name, at now. When person has
// no draft of it yet, the live one starts one, so their composer has a draft
// to change.
func (c Compose) Pin(ctx context.Context, person harness.PersonID, kind, name, text string, now time.Time) error {
	drafts, err := c.Drafts(ctx, person, kind, name)
	if err != nil {
		return err
	}
	var writes []harness.Write
	var reads []harness.RecordVersion
	if len(drafts) == 0 {
		live, err := c.Shelves[kind].Live(ctx, person, name)
		if err != nil {
			return err
		}
		first, err := draftWrite(person, kind, name, 1, Draft{Source: live.Text, From: live.From()})
		if err != nil {
			return err
		}
		writes, reads = append(writes, first), append(reads, harness.RecordVersion{ID: first.ID})
	}
	body, err := json.Marshal(Request{Kind: kind, Name: name, Text: text, Status: "open"})
	if err != nil {
		return err
	}
	writes = append(writes, harness.Write{ID: harness.RecordID(fmt.Sprintf("%s%d", RequestPrefix(person, kind, name), now.UnixMilli())), Kind: RequestKind, Body: body})
	return c.commit(ctx, person, now, harness.Transition{Owner: person, Writes: writes, Reads: reads})
}

// Requests returns the requests person pinned to name, newest first.
func (c Compose) Requests(ctx context.Context, person harness.PersonID, kind, name string) ([]KeptRequest, error) {
	records, err := c.Journal.Records(ctx, harness.Query{Prefix: RequestPrefix(person, kind, name), Kind: RequestKind})
	if err != nil {
		return nil, err
	}
	requests := []KeptRequest{}
	for _, record := range records {
		var request Request
		if record.Owner != person || json.Unmarshal(record.Body, &request) != nil {
			continue
		}
		requests = append(requests, KeptRequest{ID: record.ID, Request: request, At: record.At})
	}
	slices.SortFunc(requests, func(x, y KeptRequest) int { return y.At.Compare(x.At) })
	return requests, nil
}

func (c Compose) serveRequests(w http.ResponseWriter, r *http.Request) {
	person, kind, name, ok := c.caller(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPost {
		var in struct {
			Text string `json:"text"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest+100)).Decode(&in) != nil || strings.TrimSpace(in.Text) == "" || len(in.Text) > maxRequest {
			http.Error(w, fmt.Sprintf("a request is text of up to %d bytes", maxRequest), http.StatusBadRequest)
			return
		}
		if err := c.Pin(r.Context(), person, kind, name, strings.TrimSpace(in.Text), c.Now().UTC()); err != nil {
			writeError(w, err)
			return
		}
	}
	requests, err := c.Requests(r.Context(), person, kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, requests)
}
