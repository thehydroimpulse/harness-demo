package compose

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
)

// notes is a shelf of short texts: one that holds "(" does not compile, and
// one that holds "throw" fails its check.
type notes struct {
	live   map[string]Source
	checks int
}

func (n *notes) Live(_ context.Context, _ harness.PersonID, name string) (Source, error) {
	s, ok := n.live[name]
	if !ok {
		return Source{}, ErrNotFound
	}
	return s, nil
}

func (*notes) Compile(_, source string) error {
	if strings.Contains(source, "(") {
		return errors.New("an open paren")
	}
	return nil
}

func (n *notes) Check(_ context.Context, _ harness.PersonID, _, source string) (Check, error) {
	n.checks++
	if strings.Contains(source, "fault") {
		return Check{}, errors.New("the tool is down")
	}
	if strings.Contains(source, "throw") {
		return Check{Failed: "it threw"}, nil
	}
	return Check{Changes: []Change{{Line: source, IsAdded: true}}}, nil
}

func (n *notes) Ship(_ context.Context, _ harness.PersonID, name, source string, _ time.Time) (string, error) {
	v := len(n.live[name].Version) + 1
	n.live[name] = Source{Version: strings.Repeat("v", v), Text: source}
	return n.live[name].Version, nil
}

func server(t *testing.T) func(method, user, path, body string, out any) int {
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	c := Compose{Journal: &local.Journal{}, Shelves: map[string]Shelf{"note": &notes{live: map[string]Source{"jobs": {Text: "live"}}}}, PersonHeader: "Harness-Person", Now: func() time.Time { now = now.Add(time.Minute); return now }}
	h := c.Handler()
	return func(method, user, path, body string, out any) int {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			r.Header.Set("Harness-Person", user)
		}
		h.ServeHTTP(w, r)
		if out != nil && w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatalf("%s %s: %v in %s", method, path, err, w.Body)
			}
		}
		return w.Code
	}
}

func TestRequests(t *testing.T) {
	call := server(t)
	if code := call(http.MethodPost, "u1", "/requests/note/jobs", `{"text":"Show how long each run took"}`, nil); code != http.StatusOK {
		t.Fatalf("pin: %d", code)
	}
	var out []KeptRequest
	code := call(http.MethodPost, "u1", "/requests/note/jobs", `{"text":"Group the stages"}`, &out)
	if code != http.StatusOK || len(out) != 2 || out[0].Text != "Group the stages" || out[0].Kind != "note" || out[0].Name != "jobs" || out[1].Status != "open" {
		t.Fatalf("u1's requests on jobs: %d %+v", code, out)
	}
	if call(http.MethodGet, "u2", "/requests/note/jobs", "", &out); len(out) != 0 {
		t.Errorf("u2 sees %+v, want none of u1's requests", out)
	}
	for _, c := range []struct {
		user, path, body string
		status           int
	}{
		{"", "/requests/note/jobs", `{"text":"x"}`, http.StatusForbidden},
		{"u1", "/requests/note/Jobs!", `{"text":"x"}`, http.StatusBadRequest},
		{"u1", "/requests/note/jobs", `{"text":"  "}`, http.StatusBadRequest},
		{"u1", "/requests/note/portfolio", `{"text":"x"}`, http.StatusNotFound},
		{"u1", "/requests/poem/jobs", `{"text":"x"}`, http.StatusNotFound},
	} {
		if code := call(http.MethodPost, c.user, c.path, c.body, nil); code != c.status {
			t.Errorf("%+v: %d, want %d", c, code, c.status)
		}
	}
}

func TestDrafts(t *testing.T) {
	call := server(t)
	var drafted Drafted
	if code := call(http.MethodGet, "u1", "/drafts/note/jobs", "", &drafted); code != http.StatusOK || drafted.Live.Text != "live" || len(drafted.Drafts) != 0 {
		t.Fatalf("before a draft: %d %+v", code, drafted)
	}
	// A pinned request starts the draft from the live one.
	call(http.MethodPost, "u1", "/requests/note/jobs", `{"text":"Add a Run all button"}`, nil)
	call(http.MethodGet, "u1", "/drafts/note/jobs", "", &drafted)
	if len(drafted.Drafts) != 1 || drafted.Drafts[0].Source != "live" || drafted.Drafts[0].From != "live" || drafted.Drafts[0].Author != "u1" {
		t.Fatalf("draft after a request: %+v", drafted.Drafts)
	}

	save := func(source, from string) int {
		body, _ := json.Marshal(Draft{Source: source, From: from})
		return call(http.MethodPost, "u1", "/drafts/note/jobs", string(body), &drafted)
	}
	if code := save("two", "1"); code != http.StatusOK || len(drafted.Drafts) != 2 || drafted.Drafts[1].Source != "two" {
		t.Fatalf("save draft 2: %d %+v", code, drafted.Drafts)
	}
	if code := save("two", "1"); code != http.StatusConflict {
		t.Errorf("save from draft 1 again: %d, want 409", code)
	}
	save("three (", "2")
	if drafted.Drafts[2].Error == "" {
		t.Errorf("draft 3 compiles: %+v", drafted.Drafts[2])
	}
	save("throw", "3")

	var check Check
	if code := call(http.MethodGet, "u1", "/drafts/note/jobs/2/check", "", &check); code != http.StatusOK || !check.IsPassing() || len(check.Changes) != 1 {
		t.Errorf("check draft 2: %d %+v", code, check)
	}
	for n, want := range map[string]string{"3": "an open paren", "4": "it threw"} {
		if call(http.MethodGet, "u1", "/drafts/note/jobs/"+n+"/check", "", &check); check.Failed != want {
			t.Errorf("check draft %s: %+v, want %q", n, check, want)
		}
		if code := call(http.MethodPost, "u1", "/drafts/note/jobs/"+n+"/ship", "", nil); code != http.StatusUnprocessableEntity {
			t.Errorf("ship draft %s: %d, want 422", n, code)
		}
	}
	if code := call(http.MethodGet, "u2", "/drafts/note/jobs/2/check", "", nil); code != http.StatusNotFound {
		t.Errorf("u2 checks u1's draft: %d, want 404", code)
	}
	if code := call(http.MethodGet, "u1", "/drafts/note/jobs/2/script", "", nil); code != http.StatusNotFound {
		t.Errorf("script of a note: %d, want 404", code)
	}

	var shipped Shipped
	if code := call(http.MethodPost, "u1", "/drafts/note/jobs/2/ship", "", &shipped); code != http.StatusOK || shipped.Version != "v" {
		t.Fatalf("ship draft 2: %d %+v", code, shipped)
	}
	if call(http.MethodGet, "u2", "/drafts/note/jobs", "", &drafted); drafted.Live.Text != "two" {
		t.Errorf("live after the ship: %+v", drafted.Live)
	}
}

// TestKeptChecks checks that a draft is checked once against each live
// version, and that a check in the background serves as running until it is
// kept, and serves the error it stopped on once.
func TestKeptChecks(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	shelf := &notes{live: map[string]Source{"jobs": {Text: "live"}}}
	c := Compose{Journal: &local.Journal{}, Shelves: map[string]Shelf{"note": shelf}, Now: func() time.Time { return now }}
	if _, err := c.Save(ctx, "u1", "note", "jobs", Draft{Source: "two", From: "live"}, now); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if check, err := c.Check(ctx, "u1", "note", "jobs", 1); err != nil || !check.IsPassing() {
			t.Fatalf("check: %+v %v", check, err)
		}
	}
	if shelf.checks != 1 {
		t.Errorf("checked %d times, want once", shelf.checks)
	}
	if _, err := c.Ship(ctx, "u1", "note", "jobs", 1, now); err != nil || shelf.checks != 1 {
		t.Fatalf("ship: %v, checked %d times, want the kept check", err, shelf.checks)
	}
	if _, err := c.Check(ctx, "u1", "note", "jobs", 1); err != nil || shelf.checks != 2 {
		t.Errorf("checked %d times after live moved, want it checked again", shelf.checks)
	}

	c.Checks = &Checks{}
	c.PersonHeader = "Harness-Person"
	h := c.Handler()
	get := func(path string) (int, Check) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Harness-Person", "u1")
		h.ServeHTTP(w, r)
		var check Check
		_ = json.Unmarshal(w.Body.Bytes(), &check)
		return w.Code, check
	}
	if _, err := c.Save(ctx, "u1", "note", "jobs", Draft{Source: "fault", From: "1"}, now); err != nil {
		t.Fatal(err)
	}
	if code, check := get("/drafts/note/jobs/2/check"); code != http.StatusOK || !check.IsRunning {
		t.Fatalf("first read: %d %+v, want it running", code, check)
	}
	code := 0
	for range 100 {
		if code, _ = get("/drafts/note/jobs/2/check"); code != http.StatusOK {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if code != http.StatusInternalServerError {
		t.Errorf("a check that stopped: %d, want its error", code)
	}
	if code, check := get("/drafts/note/jobs/2/check"); code != http.StatusOK || !check.IsRunning {
		t.Errorf("after the error: %d %+v, want it running again", code, check)
	}
}
