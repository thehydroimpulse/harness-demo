package host

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/v8/goals"
)

// gludNotice is one entry of glud's notice log, as GET /notices lists it.
type gludNotice struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Job    string    `json:"job,omitempty"`
	Ticker string    `json:"ticker,omitempty"`
	Day    string    `json:"day,omitempty"`
	Ref    string    `json:"ref,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

// jobAlerts are the notices about glud's own jobs that wake the market goals:
// stuck or failing, and working again.
var jobAlerts = map[string]bool{
	"job_stalled": true, "job_failing": true, "job_recovered": true,
	"partition_late": true, "partition_failing": true, "partition_recovered": true,
}

// IsWake returns whether n wakes the market goals: a new Fed release, an FOMC
// decision added, moved or dropped, a glud job stuck or working again, a flip
// read on night prices, or a symphony flip from 3:00 PM New York time, when a
// flip that still holds is the day's decision. Earlier flips, earnings and
// one failed run do not.
func (n gludNotice) IsWake() bool {
	switch n.Kind {
	case "document_added":
		return n.Ticker == ""
	case "event_changed":
		return n.Ref == "fomc_decision"
	case "symphony_flips":
		return n.At.In(newYork).Hour() >= 15
	}
	return n.Kind == "night_flips" || jobAlerts[n.Kind]
}

// newYork is the market's time zone.
var newYork = func() *time.Location {
	l, err := time.LoadLocation(goals.Zone)
	if err != nil {
		panic(err)
	}
	return l
}()

// GludNoticeKind is the kind of glud-notice/<id>, a notice from glud's log
// that wakes the market goals.
const GludNoticeKind harness.Kind = "glud-notice"

// gludNoticeCursor keeps the id of the last notice GludNotices read.
const gludNoticeCursor harness.RecordID = "cursor/glud-notices"

// GludNotices copies the notices that wake the market goals from glud's
// GET /notices at URL, read with Client as the operator, into records, as
// Person. The first Copy starts at the end of the log, so a new host never
// wakes on old notices.
type GludNotices struct {
	Person harness.Person
	URL    string
	Client *http.Client
}

// Copy reads every notice after the last one it kept, at now.
func (g GludNotices) Copy(ctx context.Context, now time.Time) error {
	kept, err := g.Person.Journal.Records(ctx, harness.Query{ID: gludNoticeCursor})
	if err != nil {
		return err
	}
	var cursor struct {
		LastID int64 `json:"after"`
	}
	var reads []harness.RecordVersion
	if len(kept) == 1 {
		if err := json.Unmarshal(kept[0].Body, &cursor); err != nil {
			return err
		}
		reads = []harness.RecordVersion{kept[0].Exact()}
	}
	// With no cursor yet, the notices read only move it to the end of the log.
	isFirst := len(kept) == 0
	start := cursor.LastID
	var writes []harness.Write
	for {
		page, err := g.read(ctx, cursor.LastID)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			break
		}
		for _, n := range page {
			if isFirst || !n.IsWake() {
				continue
			}
			body, err := json.Marshal(n)
			if err != nil {
				return err
			}
			writes = append(writes, harness.Write{ID: harness.RecordID(fmt.Sprintf("glud-notice/%d", n.ID)), Kind: GludNoticeKind, Body: body})
		}
		cursor.LastID = page[len(page)-1].ID
	}
	if !isFirst && cursor.LastID == start {
		return nil
	}
	body, err := json.Marshal(cursor)
	if err != nil {
		return err
	}
	writes = append(writes, harness.Write{ID: gludNoticeCursor, Kind: "cursor", Body: body})
	_, err = g.Person.Commit(ctx, now, harness.Transition{Writes: writes, Reads: reads})
	return err
}

// read returns the notices after the id after.
func (g GludNotices) read(ctx context.Context, after int64) ([]gludNotice, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.URL+"?after="+strconv.FormatInt(after, 10), nil)
	if err != nil {
		return nil, err
	}
	res, err := g.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", g.URL, res.Status)
	}
	var page []gludNotice
	if err := json.NewDecoder(res.Body).Decode(&page); err != nil {
		return nil, fmt.Errorf("GET %s: %w", g.URL, err)
	}
	return page, nil
}
