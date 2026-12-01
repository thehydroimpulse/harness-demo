// Package pages keeps the pages a person writes in glud.app, and the probes
// agents run on them as they write. A page is a record the person writes,
// page/<person>/<name>, one version per save. A probe is an agent's pass over
// a span of a page, probe/<person>/<name>/<n>: the editor opens one when the
// person writes something worth checking or picks Investigate, and a root
// run of the probe program works it out and keeps what it found on the
// probe. The person accepts or declines what would change their words, and
// that choice is a version of the probe too.
package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
)

// PageKind is the kind of a page record.
const PageKind harness.Kind = "page"

// ProbeKind is the kind of a probe record.
const ProbeKind harness.Kind = "probe"

// Page is what a page record holds.
type Page struct {
	Title string `json:"title"`
	// Doc is the editor's document: its blocks, marks and embeds. A page an
	// agent writes has none, and the editor sets its Text as paragraphs.
	Doc json.RawMessage `json:"doc,omitempty"`
	// Text is the page as plain paragraphs, for agents to read and search.
	Text string `json:"text"`
	// Parent is the page this one was written from, for a sub-page.
	Parent string `json:"parent,omitempty"`
}

// KeptPage is a page with its name, version and who wrote that version: the
// person, or "agent" for a run.
type KeptPage struct {
	Name    string    `json:"name"`
	Version int       `json:"version"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Page
}

// Intent is the work a probe gives the agent on its span.
type Intent string

const (
	Check       Intent = "check"
	Investigate Intent = "investigate"
	Calculate   Intent = "calculate"
	Backtest    Intent = "backtest"
	View        Intent = "view"
)

// Status is where a probe stands.
type Status string

const (
	Running  Status = "running"
	Done     Status = "done"
	Failed   Status = "failed"
	Accepted Status = "accepted"
	Declined Status = "declined"
)

// Probe is what a probe record holds.
type Probe struct {
	// Block is the editor's id of the paragraph the span sits in.
	Block string `json:"block"`
	// Text is the span itself.
	Text      string          `json:"text"`
	Paragraph string          `json:"paragraph"`
	Intent    Intent          `json:"intent"`
	Status    Status          `json:"status"`
	Run       harness.ScopeID `json:"run"`
	Result    *Result         `json:"result,omitempty"`
	// Reason is why the probe failed.
	Reason string `json:"reason,omitempty"`
}

// Result is what a probe found, as the probe program writes it.
type Result struct {
	Title   string `json:"title"`
	Note    string `json:"note"`
	Verdict string `json:"verdict,omitempty"`
	// Rewrite is the span's words as the agent would have them.
	Rewrite string `json:"rewrite,omitempty"`
	// Blocks are notice blocks of the numbers behind the finding.
	Blocks json.RawMessage `json:"blocks,omitempty"`
	// View is a program view's TSX.
	View string `json:"view,omitempty"`
	// Page is a sub-page the agent wrote, by its name.
	Page *SubPage `json:"page,omitempty"`
}

// SubPage names a page an agent wrote from a probe.
type SubPage struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// KeptProbe is a probe with its number and when it was last written.
type KeptProbe struct {
	Number int       `json:"number"`
	At     time.Time `json:"at"`
	Probe
}

var (
	// ErrNoPage is the error for a page the person has not written.
	ErrNoPage = errors.New("no page")
	// ErrStale is the error for a save that started from a version that is
	// no longer the latest.
	ErrStale = errors.New("stale")
	// ErrBusy is the error for a probe past the most a person runs at once.
	ErrBusy = errors.New("busy")
	// ErrInvalid is the error for a request the pages cannot take.
	ErrInvalid = errors.New("invalid")
)

var pageName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)

// IsName reports whether name can name a page.
func IsName(name string) bool { return pageName.MatchString(name) }

// Book is one person's pages and probes in a journal.
type Book struct {
	Journal harness.Journal
	Person  harness.PersonID
}

func (b Book) pageID(name string) harness.RecordID {
	return harness.RecordID(fmt.Sprintf("page/%s/%s", b.Person, name))
}

func (b Book) probePrefix(name string) string {
	return fmt.Sprintf("probe/%s/%s/", b.Person, name)
}

func (b Book) probeID(name string, n int) harness.RecordID {
	return harness.RecordID(b.probePrefix(name) + strconv.Itoa(n))
}

// RunID is the root scope of probe n of page name.
func (b Book) RunID(name string, n int) harness.ScopeID {
	return harness.ScopeID(fmt.Sprintf("page/%s/%s/%d", b.Person, name, n))
}

// Pages returns the person's pages, the latest written first.
func (b Book) Pages(ctx context.Context) ([]KeptPage, error) {
	prefix := fmt.Sprintf("page/%s/", b.Person)
	records, err := b.Journal.Records(ctx, harness.Query{Prefix: prefix, Kind: PageKind, Owner: b.Person})
	if err != nil {
		return nil, err
	}
	pages := []KeptPage{}
	for _, r := range records {
		if p, ok := b.kept(r, strings.TrimPrefix(string(r.ID), prefix)); ok {
			p.Doc = nil
			pages = append(pages, p)
		}
	}
	slices.SortFunc(pages, func(x, y KeptPage) int { return y.At.Compare(x.At) })
	return pages, nil
}

// Page returns the latest version of page name.
func (b Book) Page(ctx context.Context, name string) (KeptPage, error) {
	records, err := b.Journal.Records(ctx, harness.Query{ID: b.pageID(name), Kind: PageKind})
	if err != nil {
		return KeptPage{}, err
	}
	if len(records) == 0 {
		return KeptPage{}, fmt.Errorf("%w %s", ErrNoPage, name)
	}
	p, ok := b.kept(records[0], name)
	if !ok {
		return KeptPage{}, fmt.Errorf("%w %s", ErrNoPage, name)
	}
	return p, nil
}

func (b Book) kept(r harness.Record, name string) (KeptPage, bool) {
	var p Page
	if r.Owner != b.Person || json.Unmarshal(r.Body, &p) != nil {
		return KeptPage{}, false
	}
	author := string(r.Person)
	if author == "" {
		author = "agent"
	}
	return KeptPage{Name: name, Version: r.Version, Author: author, At: r.At, Page: p}, true
}

// Save keeps p as the next version of page name, at now, and returns it. from
// is the version the save started from, 0 for a new page. A save from an
// older version returns ErrStale.
func (b Book) Save(ctx context.Context, name string, p Page, from int, now time.Time) (KeptPage, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return KeptPage{}, err
	}
	id := b.pageID(name)
	versions, err := b.commit(ctx, now, harness.Transition{
		Owner:  b.Person,
		Writes: []harness.Write{{ID: id, Kind: PageKind, Body: body}},
		Reads:  []harness.RecordVersion{{ID: id, Version: from}},
	})
	if err != nil {
		return KeptPage{}, err
	}
	return KeptPage{Name: name, Version: versions[0].Version, Author: string(b.Person), At: now, Page: p}, nil
}

// Probes returns the probes on page name, oldest first.
func (b Book) Probes(ctx context.Context, name string) ([]KeptProbe, error) {
	prefix := b.probePrefix(name)
	records, err := b.Journal.Records(ctx, harness.Query{Prefix: prefix, Kind: ProbeKind, Owner: b.Person})
	if err != nil {
		return nil, err
	}
	probes := []KeptProbe{}
	for _, r := range records {
		n, err := strconv.Atoi(strings.TrimPrefix(string(r.ID), prefix))
		var p Probe
		if err != nil || r.Owner != b.Person || json.Unmarshal(r.Body, &p) != nil {
			continue
		}
		probes = append(probes, KeptProbe{Number: n, At: r.At, Probe: p})
	}
	slices.SortFunc(probes, func(x, y KeptProbe) int { return x.Number - y.Number })
	return probes, nil
}

// Probe returns probe n of page name.
func (b Book) Probe(ctx context.Context, name string, n int) (KeptProbe, harness.Record, error) {
	records, err := b.Journal.Records(ctx, harness.Query{ID: b.probeID(name, n), Kind: ProbeKind})
	if err != nil {
		return KeptProbe{}, harness.Record{}, err
	}
	var p Probe
	if len(records) == 0 || records[0].Owner != b.Person || json.Unmarshal(records[0].Body, &p) != nil {
		return KeptProbe{}, harness.Record{}, fmt.Errorf("%w: no probe %d on %s", ErrNoPage, n, name)
	}
	return KeptProbe{Number: n, At: records[0].At, Probe: p}, records[0], nil
}

// Settle keeps the person's choice on probe n of page name: Accepted or
// Declined. A probe still running cannot be settled.
func (b Book) Settle(ctx context.Context, name string, n int, choice Status, now time.Time) (KeptProbe, error) {
	if choice != Accepted && choice != Declined {
		return KeptProbe{}, fmt.Errorf("%w: a probe is accepted or declined, not %q", ErrInvalid, choice)
	}
	p, r, err := b.Probe(ctx, name, n)
	if err != nil {
		return KeptProbe{}, err
	}
	if p.Status == Running {
		return KeptProbe{}, fmt.Errorf("%w: probe %d still runs", ErrStale, n)
	}
	p.Status = choice
	body, err := json.Marshal(p.Probe)
	if err != nil {
		return KeptProbe{}, err
	}
	_, err = b.commit(ctx, now, harness.Transition{Writes: []harness.Write{{ID: r.ID, Kind: ProbeKind, Body: body}}, Reads: []harness.RecordVersion{r.Exact()}})
	p.At = now
	return p, err
}

// commit commits t as the person, and returns ErrStale when a read moved.
func (b Book) commit(ctx context.Context, now time.Time, t harness.Transition) ([]harness.RecordVersion, error) {
	versions, err := harness.Person{ID: b.Person, Journal: b.Journal}.Commit(ctx, now, t)
	var stale interface{ Stale() bool }
	if errors.As(err, &stale) && stale.Stale() {
		return nil, fmt.Errorf("%w: %v", ErrStale, err)
	}
	return versions, err
}
