package host

import (
	"encoding/json"
	"net/http"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// Records serves the latest version of one record in Journal, with the refs
// from its versions, at GET /records/{id...}. A run's steps name records by
// id, and a reader of the run looks one up here. An id with no record is 404.
type Records struct {
	Journal harness.Journal
}

// KeptRecord is a record as Records serves it: its latest version and the
// refs from every version of it.
type KeptRecord struct {
	harness.Record
	Refs []harness.Ref `json:"refs"`
}

func (rs Records) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := harness.RecordID(r.PathValue("id"))
	records, err := rs.Journal.Records(r.Context(), harness.Query{ID: id})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(records) == 0 {
		http.Error(w, "no record "+string(id), http.StatusNotFound)
		return
	}
	refs, err := rs.Journal.Refs(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if refs == nil {
		refs = []harness.Ref{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(KeptRecord{Record: records[0], Refs: refs})
}
