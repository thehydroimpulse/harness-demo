package host_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
)

// notify stands in for glud's POST /notify: it keeps whom each notice was
// for and what it posted, and returns status with reply.
type notify struct {
	users  []string
	posted []map[string]any
	status int
	reply  string
}

func (n *notify) RoundTrip(r *http.Request) (*http.Response, error) {
	n.users = append(n.users, r.Header.Get("Glud-User"))
	var posted map[string]any
	if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
		return nil, err
	}
	n.posted = append(n.posted, posted)
	return &http.Response{StatusCode: n.status, Status: http.StatusText(n.status), Body: io.NopCloser(strings.NewReader(n.reply)), Request: r}, nil
}

// TestNoticesSend sends a member's new notice once, to its owner whatever the
// id names, with its email drawn from its blocks, and keeps it as sent or
// failed with the blocks it had. A notice @harness/notices cannot draw fails.
func TestNoticesSend(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	write := func(scope harness.ScopeID, owner harness.PersonID, id harness.RecordID, body string) {
		t.Helper()
		if err := j.Open(ctx, harness.Scope{ID: scope, Program: harness.Program{Name: "goal"}, Owner: owner}); err != nil {
			t.Fatal(err)
		}
		if _, err := j.Commit(ctx, scope, harness.Op{Seq: 1, Kind: harness.CommitOp}, harness.Transition{Writes: []harness.Write{{ID: id, Kind: host.NoticeKind, Body: json.RawMessage(body)}}}); err != nil {
			t.Fatal(err)
		}
	}
	write("goal/market/u1/close/time-1", "u1", "notice/u2/2026-12-01/kmlm",
		`{"title":"Move KMLM to cash","body":"It flips at the close","level":"act","decision_day":"2026-12-01","status":"new","blocks":[{"type":"split","label":"KMLM at the close","parts":[{"label":"TQQQ","weight":0.34}]}]}`)
	write("eval/short/dev/1", "", "notice/u1/2026-12-01/spam", `{"title":"Spam","body":"","status":"new"}`)
	write("goal/market/u1/open/time-2", "u1", "notice/u1/2026-12-01/odd", `{"title":"Odd","body":"","status":"new","blocks":[{"type":"carousel"}]}`)
	write("goal/market/u1/open/time-3", "u1", "notice/u1/2026-12-01/quiet", `{"title":"Quiet","body":"","level":"fyi","decision_day":"2026-12-01","status":"new"}`)
	glud := &notify{status: http.StatusOK, reply: `{"phones":1,"ntfy":true,"email":false}`}
	email, err := host.NoticeEmail()
	if err != nil {
		t.Fatal(err)
	}
	n := host.Notices{Person: harness.Person{ID: "operator", Journal: j}, URL: "http://glud", Client: &http.Client{Transport: glud}, Email: email}
	for range 2 {
		if err := n.Send(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(glud.users) != 1 || glud.users[0] != "u1" {
		t.Fatalf("glud got notices for %v, want one for u1", glud.users)
	}
	posted := glud.posted[0]
	mail, _ := posted["email"].(map[string]any)
	if _, ok := posted["status"]; ok || posted["blocks"] == nil {
		t.Errorf("glud got %v, want the notice's blocks and no status", posted)
	}
	if posted["decision_day"] != "2026-12-01" {
		t.Errorf("glud got %v, want the day whose decision it asks about", posted)
	}
	if posted["level"] != "act" || !strings.Contains(fmt.Sprint(mail["html"]), "KMLM at the close") || !strings.Contains(fmt.Sprint(mail["text"]), "TQQQ 34%") {
		t.Errorf("glud got %v, want the notice's level and its email drawn from its blocks", posted)
	}
	for id, want := range map[harness.RecordID]string{
		"notice/u2/2026-12-01/kmlm":  `"status":"sent"`,
		"notice/u1/2026-12-01/spam":  `"status":"failed"`,
		"notice/u1/2026-12-01/odd":   `"reason":"unknown block \"carousel\"`,
		"notice/u1/2026-12-01/quiet": `"reason":"an fyi notice names no decision"`,
	} {
		records, err := j.Records(ctx, harness.Query{ID: id})
		if err != nil || len(records) != 1 || !strings.Contains(string(records[0].Body), want) {
			t.Errorf("%s = %+v, %v, want %s", id, records, err, want)
		}
	}
	kept, err := j.Records(ctx, harness.Query{ID: "notice/u2/2026-12-01/kmlm"})
	if err != nil || !strings.Contains(string(kept[0].Body), `"blocks"`) {
		t.Errorf("sent notice %s, %v, want its blocks kept", kept[0].Body, err)
	}
}

// TestActivitiesSend puts a member's new activity version to glud once, under
// the name its id ends in, as its owner, and keeps it as sent.
func TestActivitiesSend(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	now := time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)
	if err := j.Open(ctx, harness.Scope{ID: "goal/market/u1/close/time-1", Program: harness.Program{Name: "goal"}, Owner: "u1"}); err != nil {
		t.Fatal(err)
	}
	body := `{"state":"live","title":"KMLM flips at the close","blocks":[{"type":"figures","figures":[{"label":"Odds","value":"72%"}]}],"status":"new"}`
	if _, err := j.Commit(ctx, "goal/market/u1/close/time-1", harness.Op{Seq: 1, Kind: harness.CommitOp}, harness.Transition{Writes: []harness.Write{{ID: "activity/u1/kmlm-flip", Kind: host.ActivityKind, Body: json.RawMessage(body)}}}); err != nil {
		t.Fatal(err)
	}
	var paths []string
	glud := &notify{status: http.StatusOK, reply: `{"phones":1,"ntfy":false,"email":false}`}
	transport := roundTrip(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		return glud.RoundTrip(r)
	})
	n := host.Notices{Person: harness.Person{ID: "operator", Journal: j}, URL: "http://glud/", Client: &http.Client{Transport: transport}}
	for range 2 {
		if err := n.Send(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(paths) != 1 || paths[0] != "PUT /activities/kmlm-flip" || glud.users[0] != "u1" {
		t.Fatalf("glud got %v for %v, want one PUT /activities/kmlm-flip for u1", paths, glud.users)
	}
	if _, ok := glud.posted[0]["status"]; ok || glud.posted[0]["state"] != "live" || glud.posted[0]["blocks"] == nil {
		t.Errorf("glud got %v, want the version without status", glud.posted[0])
	}
	kept, err := j.Records(ctx, harness.Query{ID: "activity/u1/kmlm-flip"})
	if err != nil || !strings.Contains(string(kept[0].Body), `"status":"sent"`) || !strings.Contains(string(kept[0].Body), `"state":"live"`) {
		t.Errorf("activity kept as %s, %v, want it sent with its state", kept[0].Body, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
