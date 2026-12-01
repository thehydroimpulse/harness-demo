package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	v8 "github.com/thehydroimpulse/harness-demo/v8"
)

// NoticeKind is the kind of a notice a member's market goal keeps for glud to
// send them: notice/<user>/<YYYY-MM-DD>/<name>, with a body that
// @harness/notices's Notice describes and status "new".
const NoticeKind harness.Kind = "notice"

// notice is what Send reads of a notice's body. Status is new until Send
// sends it, then sent with reach, or failed with reason. Send keeps the rest
// of the body as the goal wrote it.
type notice struct {
	Title  string          `json:"title"`
	Body   string          `json:"body"`
	Level  string          `json:"level,omitempty"`
	Blocks json.RawMessage `json:"blocks,omitempty"`
	Link   json.RawMessage `json:"link,omitempty"`
	// DecisionDay is the day whose decision the notice is about. glud's
	// phones show Done and Not today for it.
	DecisionDay string `json:"decision_day,omitempty"`
	Status      string `json:"status"`
}

// outcome is what Send adds to a notice's body.
type outcome struct {
	Status string          `json:"status"`
	Reach  json.RawMessage `json:"reach,omitempty"`
	Reason string          `json:"reason,omitempty"`
}

// email is a notice drawn as an email by @harness/notices. glud takes the
// notice's title as the subject.
type email struct {
	HTML string `json:"html"`
	Text string `json:"text"`
}

// NoticeEmail is the Function that draws a notice's email: @harness/notices's
// email.
func NoticeEmail() (v8.Function, error) {
	return v8.NewFunction("notice-email", `import { email } from "@harness/notices"; export default email;`)
}

// ActivityKind is the kind of a Live Activity a member's market goal keeps
// on its person's phones: activity/<user>/<name>, with a body that
// @harness/notices's Activity describes and status "new". Each new version
// starts, updates or ends it.
const ActivityKind harness.Kind = "activity"

// Notices sends each new notice and activity version a member's goal keeps to
// glud at URL, read with Client as the operator, for the person whose goal
// wrote it, whatever its id names: a notice through POST /notify with its
// email drawn by Email (NoticeEmail), an activity through
// PUT /activities/{name}. It keeps the record again, as Person, with what
// happened. A record the goal rewrote meanwhile waits for the next Send.
type Notices struct {
	Person harness.Person
	URL    string
	Client *http.Client
	Email  v8.Function
}

// Send sends the new notices and activity versions once, at now.
func (n Notices) Send(ctx context.Context, now time.Time) error {
	if err := n.sendKind(ctx, now, NoticeKind, n.sendNotice); err != nil {
		return err
	}
	return n.sendKind(ctx, now, ActivityKind, n.sendActivity)
}

// sendKind sends each new record of kind with send and keeps it with the
// outcome. An error from send other than a refusal leaves the record new
// for the next Send.
func (n Notices) sendKind(ctx context.Context, now time.Time, kind harness.Kind, send func(context.Context, harness.Record) (json.RawMessage, error)) error {
	kept, err := n.Person.Journal.Records(ctx, harness.Query{Kind: kind, Where: json.RawMessage(`{"status":"new"}`)})
	if err != nil {
		return err
	}
	for _, r := range kept {
		var out outcome
		if r.Owner == "" {
			out = outcome{Status: "failed", Reason: "only a member's goal sends " + string(kind) + "s"}
		} else if reach, err := send(ctx, r); errors.As(err, new(refusal)) {
			out = outcome{Status: "failed", Reason: err.Error()}
			slog.WarnContext(ctx, string(kind)+" not sent", "id", r.ID, "error", err)
		} else if err != nil {
			// glud is unreachable: the record waits for the next Send.
			return err
		} else {
			out = outcome{Status: "sent", Reach: reach}
			slog.InfoContext(ctx, string(kind)+" sent", "id", r.ID, "reach", string(reach))
		}
		written, err := out.applyTo(r.Body)
		if err != nil {
			return err
		}
		_, err = n.Person.Commit(ctx, now, harness.Transition{
			Writes: []harness.Write{{ID: r.ID, Kind: kind, Body: written}},
			Reads:  []harness.RecordVersion{r.Exact()},
		})
		var stale interface{ Stale() bool }
		if errors.As(err, &stale) && stale.Stale() {
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// sendNotice draws r's email and posts the notice whole, with it, to glud,
// which keeps it in its person's list, and returns the ways it reached them.
// A notice @harness/notices cannot draw is a refusal.
func (n Notices) sendNotice(ctx context.Context, r harness.Record) (json.RawMessage, error) {
	var body notice
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return nil, refusal{reason: "a notice's body is an object"}
	}
	var mail email
	if err := n.Email.Call(ctx, r.Body, &mail); err != nil {
		return nil, refusal{reason: err.Error()}
	}
	return n.post(ctx, http.MethodPost, "/notify", string(r.Owner), struct {
		notice
		Status string `json:"status,omitempty"`
		Email  email  `json:"email"`
	}{notice: body, Email: mail})
}

// activity is what sendActivity reads of an activity's body.
type activity struct {
	State   string          `json:"state"`
	Title   string          `json:"title"`
	Blocks  json.RawMessage `json:"blocks,omitempty"`
	StaleAt *time.Time      `json:"staleAt,omitempty"`
}

// sendActivity puts r's version to glud under the name its id ends in, and
// returns how many phones it started on.
func (n Notices) sendActivity(ctx context.Context, r harness.Record) (json.RawMessage, error) {
	var body activity
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return nil, refusal{reason: "an activity's body is an object"}
	}
	name := string(r.ID)[strings.LastIndex(string(r.ID), "/")+1:]
	return n.post(ctx, http.MethodPut, "/activities/"+url.PathEscape(name), string(r.Owner), body)
}

// applyTo returns body with o's fields set, and every other field as it was.
func (o outcome) applyTo(body json.RawMessage) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	delete(fields, "reach")
	delete(fields, "reason")
	set, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(set, &fields); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}

// post sends body to glud's route at path as user and returns glud's reply.
// A reply other than OK is a refusal.
func (n Notices) post(ctx context.Context, method, path, user string, body any) (json.RawMessage, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(n.URL, "/")+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(actForHeader, user)
	res, err := n.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, refusal{reason: fmt.Sprintf("glud returned %s: %s", res.Status, bytes.TrimSpace(out))}
	}
	return out, nil
}

// refusal is why a record is not sent: glud refused it, as when the notice
// is too long, or it cannot be drawn.
type refusal struct{ reason string }

func (e refusal) Error() string { return e.reason }
