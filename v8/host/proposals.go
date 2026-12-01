package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// Proposals serves the open proposals in Journal, and settles them as the
// person glud names in PersonHeader:
//
//	GET  /proposals              the person's own open proposals, newest first
//	GET  /proposals/all          everyone's open proposals, for glud's admins
//	POST /proposals/accept/{id}  applies a proposal and marks it accepted, and
//	                             returns the versions it wrote
//	POST /proposals/reject/{id}  marks a proposal rejected
//	POST /proposals/reply/{id}   adds { "text" } to a proposal's thread, and
//	                             returns the proposal's new version
//
// Settling a proposal another person settled first, or one whose reads moved
// since, returns 409.
type Proposals struct {
	Journal harness.Journal
}

// OpenProposal is a proposal as the list serves it: the record, its body, and
// the body each record it writes holds now, so a person sees the change.
type OpenProposal struct {
	harness.Record
	Proposal harness.Proposal                     `json:"proposal"`
	Current  map[harness.RecordID]json.RawMessage `json:"current"`
}

// settled is what accepting a proposal returns: the version of each record
// its commit wrote, the proposal's own among them.
type settled struct {
	Versions []harness.RecordVersion `json:"versions"`
}

// Handler serves p on a mux of its own.
func (p Proposals) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /proposals", p.serveOpen(false))
	mux.HandleFunc("GET /proposals/all", p.serveOpen(true))
	mux.HandleFunc("POST /proposals/accept/{id...}", p.serveSettle(harness.ProposalAccepted))
	mux.HandleFunc("POST /proposals/reject/{id...}", p.serveSettle(harness.ProposalRejected))
	mux.HandleFunc("POST /proposals/reply/{id...}", p.serveReply)
	return mux
}

// Open returns the open proposals owner owns, or everyone's when owner is
// empty, newest first.
func (p Proposals) Open(ctx context.Context, owner harness.PersonID) ([]OpenProposal, error) {
	records, err := p.Journal.Records(ctx, harness.Query{Kind: harness.ProposalKind, Owner: owner, Where: json.RawMessage(`{"status":"open"}`)})
	if err != nil {
		return nil, err
	}
	open := []OpenProposal{}
	for _, record := range records {
		var proposal harness.Proposal
		if err := json.Unmarshal(record.Body, &proposal); err != nil || proposal.Status != harness.ProposalOpen {
			continue
		}
		record.Body = nil
		current := map[harness.RecordID]json.RawMessage{}
		for _, w := range proposal.Transition.Writes {
			kept, err := p.Journal.Records(ctx, harness.Query{ID: w.ID})
			if err != nil {
				return nil, err
			}
			if len(kept) > 0 {
				current[w.ID] = kept[0].Body
			}
		}
		open = append(open, OpenProposal{Record: record, Proposal: proposal, Current: current})
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].At.After(open[j].At) })
	return open, nil
}

// serveOpen lists the person's own open proposals, or everyone's with all.
func (p Proposals) serveOpen(all bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner := harness.PersonID(r.Header.Get(PersonHeader))
		if owner == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		if all {
			owner = ""
		}
		open, err := p.Open(r.Context(), owner)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, open)
	}
}

func (p Proposals) serveSettle(status harness.ProposalStatus) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		person := harness.Person{ID: harness.PersonID(r.Header.Get(PersonHeader)), Journal: p.Journal}
		if person.ID == "" {
			http.Error(w, "no person", http.StatusForbidden)
			return
		}
		id := harness.RecordID(r.PathValue("id"))
		var (
			wrote []harness.RecordVersion
			err   error
		)
		if status == harness.ProposalAccepted {
			var in struct {
				Edits map[harness.RecordID]json.RawMessage `json:"edits"`
			}
			if derr := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); derr != nil && !errors.Is(derr, io.EOF) {
				http.Error(w, "the body is { \"edits\": { record id: body } }, or empty", http.StatusBadRequest)
				return
			}
			wrote, err = person.AcceptProposal(r.Context(), time.Now().UTC(), id, in.Edits)
		} else {
			err = person.RejectProposal(r.Context(), time.Now().UTC(), id)
		}
		switch {
		case err != nil:
			writeProposalError(w, err)
		case status == harness.ProposalAccepted:
			writeJSON(w, http.StatusOK, settled{Versions: wrote})
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// serveReply adds the person's reply to a proposal's thread.
func (p Proposals) serveReply(w http.ResponseWriter, r *http.Request) {
	person := harness.Person{ID: harness.PersonID(r.Header.Get(PersonHeader)), Journal: p.Journal}
	if person.ID == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		http.Error(w, "the body is { \"text\": the reply }", http.StatusBadRequest)
		return
	}
	version, err := person.ReplyToProposal(r.Context(), time.Now().UTC(), harness.RecordID(r.PathValue("id")), in.Text)
	if err != nil {
		writeProposalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, version)
}

// writeProposalError writes err from settling or replying to a proposal: 409
// when the proposal or a record it read moved, 403 when it is not the
// person's, and 422 otherwise.
func writeProposalError(w http.ResponseWriter, err error) {
	var stale interface{ Stale() bool }
	switch {
	case errors.As(err, &stale) && stale.Stale():
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, harness.ErrNotYours):
		http.Error(w, err.Error(), http.StatusForbidden)
	default:
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
	}
}
