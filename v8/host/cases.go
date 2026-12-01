package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
)

// CaseKind is the kind of a case kept from a real run.
const CaseKind harness.Kind = "case"

// Cases keeps a market goal's run as an eval case of the market suite: POST
// /cases/{id...} reads the run whose root is id and writes case/market/<id
// after goal/market/>, kind "case", as the person glud names in
// PersonHeader. Only the run's owner keeps it, and the case is theirs alone,
// since it holds what their tools returned. It returns the record's version.
type Cases struct {
	Journal harness.Journal
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

func (cs Cases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user := harness.PersonID(r.Header.Get(PersonHeader))
	if user == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return
	}
	root := harness.ScopeID(r.PathValue("id"))
	name, ok := strings.CutPrefix(string(root), "goal/market/")
	if !ok {
		http.Error(w, "not a market goal's run", http.StatusNotFound)
		return
	}
	scope, err := cs.Journal.Scope(r.Context(), root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if scope.Owner != user {
		http.Error(w, "only the run's owner keeps it as a case", http.StatusForbidden)
		return
	}
	if scope.Parent != "" {
		http.Error(w, "only a whole wake's run is a case, not a step inside it", http.StatusConflict)
		return
	}
	c, err := RunCase(r.Context(), cs.Journal, root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	body, err := json.Marshal(c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	now := time.Now
	if cs.Now != nil {
		now = cs.Now
	}
	person := harness.Person{ID: user, Journal: cs.Journal}
	versions, err := person.Commit(r.Context(), now().UTC(), harness.Transition{
		Writes: []harness.Write{{ID: harness.RecordID("case/market/" + name), Kind: CaseKind, Body: body}},
		Owner:  user,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(versions[0])
}

// RunCase is the finished run whose root is root as an eval case: its input,
// the records it read as they stood before it wrote any, the result each of
// its tool calls got, and, as expected, its answer and the records it wrote.
func RunCase(ctx context.Context, j harness.Journal, root harness.ScopeID) (evals.Case, error) {
	scopes, err := j.Tree(ctx, root)
	if err != nil {
		return evals.Case{}, err
	}
	var top harness.Scope
	inTree := map[harness.ScopeID]bool{}
	for _, s := range scopes {
		inTree[s.ID] = true
		if s.ID == root {
			top = s
		}
	}
	done, ok := top.State.(harness.Done)
	if !ok {
		return evals.Case{}, errors.New("the run has not finished")
	}
	c := evals.Case{ID: strings.ReplaceAll(strings.TrimPrefix(string(root), "goal/market/"), "/", "-"), Split: evals.Dev, Input: top.Input}
	read := map[harness.RecordID]bool{}
	var written []harness.RecordID
	for _, s := range scopes {
		ops, err := j.Ops(ctx, s.ID)
		if err != nil {
			return evals.Case{}, err
		}
		for _, op := range ops {
			switch op.Kind {
			case harness.ToolOp:
				var result harness.ToolResult
				if err := json.Unmarshal(op.Result, &result); err != nil {
					return evals.Case{}, fmt.Errorf("%s op %d: %w", s.ID, op.Seq, err)
				}
				c.Tools = append(c.Tools, evals.HeldTool{Digest: op.Digest, Result: result})
			case harness.QueryOp:
				var records []harness.Record
				if err := json.Unmarshal(op.Result, &records); err != nil {
					return evals.Case{}, fmt.Errorf("%s op %d: %w", s.ID, op.Seq, err)
				}
				for _, rec := range records {
					if !inTree[rec.Scope] && !read[rec.ID] {
						read[rec.ID] = true
						c.Records = append(c.Records, harness.Write{ID: rec.ID, Kind: rec.Kind, Body: rec.Body})
					}
				}
			case harness.CommitOp:
				var committed harness.Committed
				if err := json.Unmarshal(op.Result, &committed); err != nil {
					return evals.Case{}, fmt.Errorf("%s op %d: %w", s.ID, op.Seq, err)
				}
				for _, v := range committed.Versions {
					if !slices.Contains(written, v.ID) {
						written = append(written, v.ID)
					}
				}
			}
		}
	}
	expected := runExpectation{Result: done.Result}
	for _, id := range written {
		latest, err := j.Records(ctx, harness.Query{ID: id})
		if err != nil {
			return evals.Case{}, err
		}
		// A later run may have written the record again since.
		if len(latest) == 1 && inTree[latest[0].Scope] {
			expected.Writes = append(expected.Writes, harness.Write{ID: id, Kind: latest[0].Kind, Body: latest[0].Body})
		}
	}
	if c.Expected, err = json.Marshal(expected); err != nil {
		return evals.Case{}, err
	}
	return c, nil
}

// runExpectation is what the real run did: its result, and the records it
// wrote, each as it last wrote it.
type runExpectation struct {
	Result json.RawMessage `json:"result"`
	Writes []harness.Write `json:"writes,omitempty"`
}
