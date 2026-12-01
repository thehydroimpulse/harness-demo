// Package compose keeps each person's drafts of the things they can change
// with their agent, such as a program's view or a trading system, and the
// requests they pin to them. A draft is a run of numbered versions that the
// person and their composer both write. A shelf for each kind of thing
// checks a version against the live one and ships it.
package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// DraftKind is the kind of a draft record.
const DraftKind harness.Kind = "draft"

// Draft is one version of a person's draft, kept as
// draft/<person>/<kind>/<name>/<number>. The person and their composer both
// write the next number. Nothing a draft holds reaches anyone else until it
// ships.
type Draft struct {
	Source string `json:"source"`
	// From is what this version started from: the number of the version
	// before it, or the live one, as "live" or "live@3".
	From string `json:"from"`
	// Meets are the requests this version meets.
	Meets []harness.RecordID `json:"meets,omitempty"`
}

// DraftVersion is a draft as the compose screen lists it.
type DraftVersion struct {
	Number int `json:"number"`
	Draft
	// Author is the person who wrote it, or "agent" for the composer.
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	// Error is why the source does not compile, when it does not.
	Error string `json:"error,omitempty"`
}

// Source is what a name holds live, and the version it is, which is empty for
// one that was never shipped.
type Source struct {
	Version string `json:"version,omitempty"`
	Text    string `json:"text"`
}

// From is where a draft that starts from s starts: "live", or "live@3" for
// version 3.
func (s Source) From() string {
	if s.Version == "" {
		return "live"
	}
	return "live@" + s.Version
}

// Check is how a draft does next to the live one.
type Check struct {
	// Failed is why the draft does not pass.
	Failed string `json:"failed,omitempty"`
	// Unknown are the parts a view draws that a page does not have.
	Unknown []string `json:"unknown,omitempty"`
	// Changes are the lines of a view's outline that differ from the live
	// view's.
	Changes []Change `json:"changes"`
	// Backtests are a system's runs next to the live system's.
	Backtests []Backtest `json:"backtests,omitempty"`
	// Replays are an agent's past wakes run again on the draft and on the
	// live version.
	Replays []Replay `json:"replays,omitempty"`
	// IsRunning is set while the check has not finished.
	IsRunning bool `json:"running,omitempty"`
}

// IsPassing reports whether the draft passed.
func (c Check) IsPassing() bool { return c.Failed == "" && len(c.Unknown) == 0 }

// Change is one line of an outline that a draft adds or removes.
type Change struct {
	Line    string `json:"line"`
	IsAdded bool   `json:"added"`
}

// Backtest is a system's draft and its live version traded over the same
// sessions.
type Backtest struct {
	// Label names the sessions, such as "2015 to 2021".
	Label string `json:"label"`
	Live  Scores `json:"live"`
	Draft Scores `json:"draft"`
}

// Scores are what a backtest scores, as fractions.
type Scores struct {
	Annual      float64 `json:"annual"`
	MaxDrawdown float64 `json:"max_drawdown"`
	Turnover    float64 `json:"turnover"`
}

// Replay is one past wake of an agent, run again on its draft and on its
// live version.
type Replay struct {
	// Label names the wake, such as "2026-11-30 close".
	Label string  `json:"label"`
	Live  Outcome `json:"live"`
	Draft Outcome `json:"draft"`
}

// Outcome is how one version did on a replayed wake: whether it passed the
// wake's grading, why not, and the result its run returned.
type Outcome struct {
	IsPassing bool   `json:"passed"`
	Reason    string `json:"reason,omitempty"`
	Result    string `json:"result,omitempty"`
}

// Shelf is where one kind of draft goes live, such as program views.
type Shelf interface {
	// Live returns what name holds live for person.
	Live(ctx context.Context, person harness.PersonID, name string) (Source, error)
	// Compile returns why source does not compile, or nil.
	Compile(name, source string) error
	// Check checks source against what name holds live, as person.
	Check(ctx context.Context, person harness.PersonID, name, source string) (Check, error)
	// Ship makes source live, as person, at now, and returns its version.
	Ship(ctx context.Context, person harness.PersonID, name, source string, now time.Time) (string, error)
}

// Scripter is a shelf that compiles a draft for the page to run, as views do.
type Scripter interface {
	Script(name, source string) (string, error)
}

// ErrNotFound is the error for a name or a draft there is none of.
var ErrNotFound = errors.New("not found")

// ErrInvalid is the error for a draft that does not compile.
var ErrInvalid = errors.New("it does not compile")

// ErrFailedCheck is the error for a draft that fails its check.
var ErrFailedCheck = errors.New("it fails its check")

// ErrStale is the error for a save or a ship that started from a draft
// version that is no longer the latest.
var ErrStale = errors.New("stale")

// Compose keeps each person's drafts and requests, of each kind it has a
// shelf for:
//
//	GET  /requests/{kind}/{name}              the requests the caller pinned, newest first
//	POST /requests/{kind}/{name}              pins one, as {"text"}
//	GET  /drafts/{kind}/{name}                the live source and the caller's drafts of it, oldest first
//	POST /drafts/{kind}/{name}                saves the next draft, as {"source", "from"}
//	GET  /drafts/{kind}/{name}/{n}/check      draft n next to the live one
//	GET  /drafts/{kind}/{name}/{n}/script     draft n, compiled for the page, for a Scripter shelf
//	POST /drafts/{kind}/{name}/{n}/ship       makes draft n live, once its check passes
//
// PersonHeader names the caller. Who may ship is glud's to check.
type Compose struct {
	Journal      harness.Journal
	Shelves      map[string]Shelf
	PersonHeader string
	Now          func() time.Time
	// Checks holds the checks still running, so GET .../check starts one at
	// most once and returns at once. When nil, it waits for the check.
	Checks *Checks
}

// Checks are the checks running in the background, by the id their result
// is kept at.
type Checks struct {
	mu      sync.Mutex
	running map[harness.RecordID]bool
	// failures are the errors of checks that stopped, until they are served.
	failures map[harness.RecordID]error
}

// Start runs check in the background unless one for id already runs. It
// returns the error a check for id stopped on since the last call, and then
// starts none, so the next call tries again.
func (cs *Checks) Start(id harness.RecordID, check func() error) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.failures[id]; err != nil {
		delete(cs.failures, id)
		return err
	}
	if cs.running[id] {
		return nil
	}
	if cs.running == nil {
		cs.running = map[harness.RecordID]bool{}
		cs.failures = map[harness.RecordID]error{}
	}
	cs.running[id] = true
	go func() {
		err := check()
		cs.mu.Lock()
		defer cs.mu.Unlock()
		delete(cs.running, id)
		if err != nil {
			cs.failures[id] = err
		}
	}()
	return nil
}

// CheckKind is the kind of a kept check.
const CheckKind harness.Kind = "check"

// KeptCheck is a draft's check as kept at check/<person>/<kind>/<name>/<n>,
// with the live version it was checked against. The person's composer reads
// it to see why a draft failed.
type KeptCheck struct {
	Check
	Live string `json:"live"`
}

// Handler serves c on a mux of its own.
func (c Compose) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /requests/{kind}/{name}", c.serveRequests)
	mux.HandleFunc("POST /requests/{kind}/{name}", c.serveRequests)
	mux.HandleFunc("GET /drafts/{kind}/{name}", c.serveDrafts)
	mux.HandleFunc("POST /drafts/{kind}/{name}", c.serveSave)
	mux.HandleFunc("GET /drafts/{kind}/{name}/{n}/check", c.serveCheck)
	mux.HandleFunc("GET /drafts/{kind}/{name}/{n}/script", c.serveScript)
	mux.HandleFunc("POST /drafts/{kind}/{name}/{n}/ship", c.serveShip)
	return mux
}

// DraftPrefix starts the id of every version of person's draft of name.
func DraftPrefix(person harness.PersonID, kind, name string) string {
	return fmt.Sprintf("draft/%s/%s/%s/", person, kind, name)
}

func draftWrite(person harness.PersonID, kind, name string, n int, d Draft) (harness.Write, error) {
	body, err := json.Marshal(d)
	return harness.Write{ID: harness.RecordID(fmt.Sprintf("%s%d", DraftPrefix(person, kind, name), n)), Kind: DraftKind, Body: body}, err
}

// shelf returns the shelf for kind.
func (c Compose) shelf(kind string) (Shelf, error) {
	s, ok := c.Shelves[kind]
	if !ok {
		return nil, fmt.Errorf("%w: no kind %s", ErrNotFound, kind)
	}
	return s, nil
}

// Drafts returns person's drafts of name, oldest first.
func (c Compose) Drafts(ctx context.Context, person harness.PersonID, kind, name string) ([]DraftVersion, error) {
	shelf, err := c.shelf(kind)
	if err != nil {
		return nil, err
	}
	prefix := DraftPrefix(person, kind, name)
	records, err := c.Journal.Records(ctx, harness.Query{Prefix: prefix, Kind: DraftKind})
	if err != nil {
		return nil, err
	}
	drafts := []DraftVersion{}
	for _, record := range records {
		n, err := strconv.Atoi(strings.TrimPrefix(string(record.ID), prefix))
		var d Draft
		if err != nil || record.Owner != person || json.Unmarshal(record.Body, &d) != nil {
			continue
		}
		author := string(record.Person)
		if author == "" {
			author = "agent"
		}
		v := DraftVersion{Number: n, Draft: d, Author: author, At: record.At}
		if err := shelf.Compile(name, d.Source); err != nil {
			v.Error = err.Error()
		}
		drafts = append(drafts, v)
	}
	slices.SortFunc(drafts, func(x, y DraftVersion) int { return x.Number - y.Number })
	return drafts, nil
}

// Save keeps d as person's next draft of name, at now, and returns its
// number. It returns ErrStale when d.From is not the latest draft's number.
func (c Compose) Save(ctx context.Context, person harness.PersonID, kind, name string, d Draft, now time.Time) (int, error) {
	drafts, err := c.Drafts(ctx, person, kind, name)
	if err != nil {
		return 0, err
	}
	latest := 0
	if len(drafts) > 0 {
		latest = drafts[len(drafts)-1].Number
	}
	isNext := d.From == strconv.Itoa(latest) || latest == 0 && strings.HasPrefix(d.From, "live")
	if !isNext {
		return 0, fmt.Errorf("%w: the latest draft is %d", ErrStale, latest)
	}
	write, err := draftWrite(person, kind, name, latest+1, d)
	if err != nil {
		return 0, err
	}
	return latest + 1, c.commit(ctx, person, now, harness.Transition{Owner: person, Writes: []harness.Write{write}, Reads: []harness.RecordVersion{{ID: write.ID}}})
}

// draft returns person's draft n of name.
func (c Compose) draft(ctx context.Context, person harness.PersonID, kind, name string, n int) (DraftVersion, error) {
	drafts, err := c.Drafts(ctx, person, kind, name)
	if err != nil {
		return DraftVersion{}, err
	}
	i := slices.IndexFunc(drafts, func(d DraftVersion) bool { return d.Number == n })
	if i < 0 {
		return DraftVersion{}, fmt.Errorf("%w: no draft %d of %s %s", ErrNotFound, n, kind, name)
	}
	return drafts[i], nil
}

// checkID is where person's check of draft n of name is kept.
func checkID(person harness.PersonID, kind, name string, n int) harness.RecordID {
	return harness.RecordID(fmt.Sprintf("check/%s/%s/%s/%d", person, kind, name, n))
}

// keptCheck returns the check kept for person's draft n of name against
// live, and whether there is one.
func (c Compose) keptCheck(ctx context.Context, person harness.PersonID, kind, name string, n int, live Source) (Check, bool, error) {
	records, err := c.Journal.Records(ctx, harness.Query{ID: checkID(person, kind, name, n), Owner: person})
	if err != nil {
		return Check{}, false, err
	}
	for _, r := range records {
		var kept KeptCheck
		if r.Owner == person && json.Unmarshal(r.Body, &kept) == nil && kept.Live == live.From() {
			return kept.Check, true, nil
		}
	}
	return Check{}, false, nil
}

// Check checks person's draft n of name against the live one, and keeps
// the result, so a draft is checked once against each live version.
func (c Compose) Check(ctx context.Context, person harness.PersonID, kind, name string, n int) (Check, error) {
	d, err := c.draft(ctx, person, kind, name, n)
	if err != nil {
		return Check{}, err
	}
	if d.Error != "" {
		return Check{Failed: d.Error, Changes: []Change{}}, nil
	}
	live, err := c.Shelves[kind].Live(ctx, person, name)
	if err != nil {
		return Check{}, err
	}
	if kept, ok, err := c.keptCheck(ctx, person, kind, name, n, live); ok || err != nil {
		return kept, err
	}
	check, err := c.Shelves[kind].Check(ctx, person, name, d.Source)
	if err != nil {
		return Check{}, err
	}
	if check.Changes == nil {
		check.Changes = []Change{}
	}
	body, err := json.Marshal(KeptCheck{Check: check, Live: live.From()})
	if err != nil {
		return Check{}, err
	}
	write := harness.Write{ID: checkID(person, kind, name, n), Kind: CheckKind, Body: body}
	return check, c.commit(ctx, person, c.Now().UTC(), harness.Transition{Owner: person, Writes: []harness.Write{write}})
}

// Ship makes person's draft n of name live, at now, once its check passes,
// and returns the version it ships as.
func (c Compose) Ship(ctx context.Context, person harness.PersonID, kind, name string, n int, now time.Time) (string, error) {
	d, err := c.draft(ctx, person, kind, name, n)
	if err != nil {
		return "", err
	}
	if d.Error != "" {
		return "", fmt.Errorf("%w: %s", ErrInvalid, d.Error)
	}
	check, err := c.Check(ctx, person, kind, name, n)
	switch {
	case err != nil:
		return "", err
	case check.Failed != "":
		return "", fmt.Errorf("%w: %s", ErrFailedCheck, check.Failed)
	case len(check.Unknown) > 0:
		return "", fmt.Errorf("%w: it draws parts a page does not have: %s", ErrFailedCheck, strings.Join(check.Unknown, ", "))
	}
	return c.Shelves[kind].Ship(ctx, person, name, d.Source, now)
}

// commit commits t as person, and returns ErrStale when a read moved.
func (c Compose) commit(ctx context.Context, person harness.PersonID, now time.Time, t harness.Transition) error {
	p := harness.Person{ID: person, Journal: c.Journal}
	_, err := p.Commit(ctx, now, t)
	var stale interface{ Stale() bool }
	if errors.As(err, &stale) && stale.Stale() {
		return fmt.Errorf("%w: %v", ErrStale, err)
	}
	return err
}

// thingName is the name of a thing a person drafts: lowercase words joined
// by hyphens.
var thingName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// caller returns the person the request names, its kind and its name, or
// writes why there is none.
func (c Compose) caller(w http.ResponseWriter, r *http.Request) (harness.PersonID, string, string, bool) {
	person := harness.PersonID(r.Header.Get(c.PersonHeader))
	if person == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return "", "", "", false
	}
	kind, name := r.PathValue("kind"), r.PathValue("name")
	if _, err := c.shelf(kind); err != nil {
		writeError(w, err)
		return "", "", "", false
	}
	if len(name) > 60 || !thingName.MatchString(name) {
		http.Error(w, "no "+kind+" "+name, http.StatusBadRequest)
		return "", "", "", false
	}
	return person, kind, name, true
}

// draftNumber returns what caller does and the draft number the request
// names, or writes why there is none.
func (c Compose) draftNumber(w http.ResponseWriter, r *http.Request) (harness.PersonID, string, string, int, bool) {
	person, kind, name, ok := c.caller(w, r)
	if !ok {
		return "", "", "", 0, false
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		http.Error(w, "no draft "+r.PathValue("n"), http.StatusBadRequest)
		return "", "", "", 0, false
	}
	return person, kind, name, n, true
}

// Drafted is what GET /drafts/{kind}/{name} serves.
type Drafted struct {
	Live   Source         `json:"live"`
	Drafts []DraftVersion `json:"drafts"`
}

func (c Compose) serveDrafts(w http.ResponseWriter, r *http.Request) {
	person, kind, name, ok := c.caller(w, r)
	if !ok {
		return
	}
	live, err := c.Shelves[kind].Live(r.Context(), person, name)
	if err != nil {
		writeError(w, err)
		return
	}
	drafts, err := c.Drafts(r.Context(), person, kind, name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, Drafted{Live: live, Drafts: drafts})
}

// maxDraft is the largest source a draft holds, in bytes.
const maxDraft = 200_000

func (c Compose) serveSave(w http.ResponseWriter, r *http.Request) {
	person, kind, name, ok := c.caller(w, r)
	if !ok {
		return
	}
	var d Draft
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDraft)).Decode(&d) != nil || strings.TrimSpace(d.Source) == "" {
		http.Error(w, fmt.Sprintf("a draft is a source of up to %d bytes", maxDraft), http.StatusBadRequest)
		return
	}
	d.Meets = nil
	if _, err := c.Save(r.Context(), person, kind, name, d, c.Now().UTC()); err != nil {
		writeError(w, err)
		return
	}
	c.serveDrafts(w, r)
}

func (c Compose) serveCheck(w http.ResponseWriter, r *http.Request) {
	person, kind, name, n, ok := c.draftNumber(w, r)
	if !ok {
		return
	}
	if c.Checks != nil {
		c.serveCheckInBackground(w, r, person, kind, name, n)
		return
	}
	check, err := c.Check(r.Context(), person, kind, name, n)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, check)
}

func (c Compose) serveScript(w http.ResponseWriter, r *http.Request) {
	person, kind, name, n, ok := c.draftNumber(w, r)
	if !ok {
		return
	}
	scripter, ok := c.Shelves[kind].(Scripter)
	if !ok {
		writeError(w, fmt.Errorf("%w: a %s draws no script", ErrNotFound, kind))
		return
	}
	d, err := c.draft(r.Context(), person, kind, name, n)
	if err != nil {
		writeError(w, err)
		return
	}
	script, err := scripter.Script(name, d.Source)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/javascript")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(script))
}

// serveCheckInBackground serves the kept check of draft n, or starts it and
// serves a check that is still running.
func (c Compose) serveCheckInBackground(w http.ResponseWriter, r *http.Request, person harness.PersonID, kind, name string, n int) {
	live, err := c.Shelves[kind].Live(r.Context(), person, name)
	if err != nil {
		writeError(w, err)
		return
	}
	check, ok, err := c.keptCheck(r.Context(), person, kind, name, n, live)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		ctx := context.WithoutCancel(r.Context())
		err := c.Checks.Start(checkID(person, kind, name, n), func() error {
			_, err := c.Check(ctx, person, kind, name, n)
			return err
		})
		if err != nil {
			writeError(w, err)
			return
		}
		check = Check{IsRunning: true, Changes: []Change{}}
	}
	writeJSON(w, check)
}

// Shipped is what a ship returns: the version that is live now.
type Shipped struct {
	Version string `json:"version"`
}

func (c Compose) serveShip(w http.ResponseWriter, r *http.Request) {
	person, kind, name, n, ok := c.draftNumber(w, r)
	if !ok {
		return
	}
	version, err := c.Ship(r.Context(), person, kind, name, n, c.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, Shipped{Version: version})
}

// writeError writes err with the status that fits it.
func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrStale):
		status = http.StatusConflict
	case errors.Is(err, ErrInvalid), errors.Is(err, ErrFailedCheck):
		status = http.StatusUnprocessableEntity
	}
	http.Error(w, err.Error(), status)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
