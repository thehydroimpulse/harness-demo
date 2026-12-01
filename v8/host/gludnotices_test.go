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

// noticeLog serves glud's GET /notices from log.
type noticeLog struct{ log []map[string]any }

func (l *noticeLog) RoundTrip(r *http.Request) (*http.Response, error) {
	var after float64
	_, _ = fmt.Sscan(r.URL.Query().Get("after"), &after)
	page := []map[string]any{}
	for _, n := range l.log {
		if n["id"].(float64) > after {
			page = append(page, n)
		}
	}
	body, _ := json.Marshal(page)
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(string(body))), Request: r}, nil
}

// TestGludNoticesCopy starts at the end of glud's log, then keeps only the
// notices that wake the market goals.
func TestGludNoticesCopy(t *testing.T) {
	ctx := context.Background()
	j := &local.Journal{}
	glud := &noticeLog{}
	add := func(id int, at, kind, extra string) {
		var n map[string]any
		if err := json.Unmarshal(fmt.Appendf(nil, `{"id":%d,"at":%q,"kind":%q%s}`, id, at, kind, extra), &n); err != nil {
			t.Fatal(err)
		}
		glud.log = append(glud.log, n)
	}
	add(1, "2026-12-01T14:00:00Z", "job_stalled", "")
	g := host.GludNotices{Person: harness.Person{ID: "glud", Journal: j}, URL: "http://glud/notices", Client: &http.Client{Transport: glud}}
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)
	if err := g.Copy(ctx, now); err != nil {
		t.Fatal(err)
	}
	add(2, "2026-12-01T17:00:00Z", "symphony_flips", `,"detail":"KMLM now SQQQ"`) // noon in New York
	add(3, "2026-12-01T20:15:00Z", "symphony_flips", `,"detail":"KMLM now SQQQ"`) // 3:15 PM
	add(4, "2026-12-01T20:20:00Z", "document_added", `,"ticker":"NVDA"`)
	add(5, "2026-12-01T20:21:00Z", "document_added", `,"ref":"https://www.federalreserve.gov/x"`)
	add(6, "2026-12-01T20:22:00Z", "event_changed", `,"ref":"fomc_decision"`)
	add(7, "2026-12-01T20:23:00Z", "job_failed", "")
	add(8, "2026-12-01T20:24:00Z", "partition_late", "")
	for range 2 {
		if err := g.Copy(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := j.Records(ctx, harness.Query{Kind: host.GludNoticeKind})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range kept {
		ids = append(ids, string(r.ID))
		if r.Version != 1 {
			t.Errorf("%s written %d times", r.ID, r.Version)
		}
	}
	if got := strings.Join(ids, " "); got != "glud-notice/3 glud-notice/5 glud-notice/6 glud-notice/8" {
		t.Errorf("kept %s", got)
	}
	cursor, err := j.Records(ctx, harness.Query{ID: "cursor/glud-notices"})
	if err != nil || len(cursor) != 1 || string(cursor[0].Body) != `{"after":8}` {
		t.Errorf("cursor %+v, %v", cursor, err)
	}
}
