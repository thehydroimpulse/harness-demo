package pages

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// Handler serves the caller's pages and the probes on them:
//
//	GET  /pages                          the caller's pages, the latest written first
//	GET  /pages/{name}                   a page and its probes
//	PUT  /pages/{name}                   saves the next version, as {"title", "doc", "text", "from"}
//	POST /pages/{name}/probes            starts a probe, as {"block", "text", "paragraph", "intent"}
//	POST /pages/{name}/probes/{n}/settle keeps the caller's choice, as {"status": "accepted" or "declined"}
//	GET  /pages/{name}/probes/{n}/view   the view probe n wrote, compiled for the page
//	GET  /pages/{name}/probes/{n}/run    probe n's run, served by Runs: its tree, or live as an event stream
//
// PersonHeader names the caller.
type Handler struct {
	Journal harness.Journal
	Probes  *Probes
	// Runs serves a run's tree by the path value "id", as harness/http.Runs.
	Runs         http.Handler
	PersonHeader string
	Now          func() time.Time
}

// PageWithProbes is what GET /pages/{name} serves.
type PageWithProbes struct {
	Page   KeptPage    `json:"page"`
	Probes []KeptProbe `json:"probes"`
}

// maxPage is the largest page a save holds, in bytes.
const maxPage = 1 << 20

// Handler serves h on a mux of its own.
func (h Handler) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /pages", h.servePages)
	mux.HandleFunc("GET /pages/{name}", h.servePage)
	mux.HandleFunc("PUT /pages/{name}", h.serveSave)
	mux.HandleFunc("POST /pages/{name}/probes", h.serveProbe)
	mux.HandleFunc("POST /pages/{name}/probes/{n}/settle", h.serveSettle)
	mux.HandleFunc("GET /pages/{name}/probes/{n}/view", h.serveView)
	mux.HandleFunc("GET /pages/{name}/probes/{n}/run", h.serveRun)
	return mux
}

// book returns the caller's book, or writes why there is none.
func (h Handler) book(w http.ResponseWriter, r *http.Request) (Book, bool) {
	person := harness.PersonID(r.Header.Get(h.PersonHeader))
	if person == "" {
		http.Error(w, "no person", http.StatusForbidden)
		return Book{}, false
	}
	return Book{Journal: h.Journal, Person: person}, true
}

// named returns the caller's book and the page the path names.
func (h Handler) named(w http.ResponseWriter, r *http.Request) (Book, string, bool) {
	b, ok := h.book(w, r)
	if !ok {
		return Book{}, "", false
	}
	name := r.PathValue("name")
	if !IsName(name) {
		http.Error(w, "no page "+name, http.StatusBadRequest)
		return Book{}, "", false
	}
	return b, name, true
}

func (h Handler) servePages(w http.ResponseWriter, r *http.Request) {
	b, ok := h.book(w, r)
	if !ok {
		return
	}
	pages, err := b.Pages(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pages)
}

func (h Handler) servePage(w http.ResponseWriter, r *http.Request) {
	b, name, ok := h.named(w, r)
	if !ok {
		return
	}
	page, err := b.Page(r.Context(), name)
	if err != nil {
		writeError(w, err)
		return
	}
	probes, err := b.Probes(r.Context(), name)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, PageWithProbes{Page: page, Probes: probes})
}

func (h Handler) serveSave(w http.ResponseWriter, r *http.Request) {
	b, name, ok := h.named(w, r)
	if !ok {
		return
	}
	var in struct {
		Page
		From int `json:"from"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPage)).Decode(&in) != nil {
		http.Error(w, "a page is {title, doc, text, from} of up to 1 MB", http.StatusBadRequest)
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Parent = ""
	if kept, err := b.Page(r.Context(), name); err == nil {
		in.Parent = kept.Parent
	}
	page, err := b.Save(r.Context(), name, in.Page, in.From, h.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	page.Doc = nil
	writeJSON(w, http.StatusOK, page)
}

func (h Handler) serveProbe(w http.ResponseWriter, r *http.Request) {
	b, name, ok := h.named(w, r)
	if !ok {
		return
	}
	var in Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 6*maxSpan)).Decode(&in) != nil {
		http.Error(w, "a probe is {block, text, paragraph, intent}", http.StatusBadRequest)
		return
	}
	p, err := h.Probes.Start(r.Context(), b, name, in, h.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, p)
}

// probe returns the caller's book, the page and the probe number the path
// names.
func (h Handler) probe(w http.ResponseWriter, r *http.Request) (Book, string, int, bool) {
	b, name, ok := h.named(w, r)
	if !ok {
		return Book{}, "", 0, false
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		http.Error(w, "no probe "+r.PathValue("n"), http.StatusBadRequest)
		return Book{}, "", 0, false
	}
	return b, name, n, true
}

func (h Handler) serveSettle(w http.ResponseWriter, r *http.Request) {
	b, name, n, ok := h.probe(w, r)
	if !ok {
		return
	}
	var in struct {
		Status Status `json:"status"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 200)).Decode(&in) != nil {
		http.Error(w, `a choice is {"status": "accepted" or "declined"}`, http.StatusBadRequest)
		return
	}
	p, err := b.Settle(r.Context(), name, n, in.Status, h.Now().UTC())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h Handler) serveView(w http.ResponseWriter, r *http.Request) {
	b, name, n, ok := h.probe(w, r)
	if !ok {
		return
	}
	p, _, err := b.Probe(r.Context(), name, n)
	if err != nil {
		writeError(w, err)
		return
	}
	if p.Result == nil || p.Result.View == "" {
		http.Error(w, "probe "+strconv.Itoa(n)+" wrote no view", http.StatusNotFound)
		return
	}
	script, err := views.Compile(name+"-"+strconv.Itoa(n), p.Result.View)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "text/javascript")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(script))
}

func (h Handler) serveRun(w http.ResponseWriter, r *http.Request) {
	b, name, n, ok := h.probe(w, r)
	if !ok {
		return
	}
	p, _, err := b.Probe(r.Context(), name, n)
	if err != nil {
		writeError(w, err)
		return
	}
	r.SetPathValue("id", string(p.Run))
	h.Runs.ServeHTTP(w, r)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNoPage):
		status = http.StatusNotFound
	case errors.Is(err, ErrStale):
		status = http.StatusConflict
	case errors.Is(err, ErrBusy):
		status = http.StatusTooManyRequests
	case errors.Is(err, ErrInvalid):
		status = http.StatusBadRequest
	}
	http.Error(w, err.Error(), status)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
