package host_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/harness"
	"github.com/thehydroimpulse/harness-demo/harness/evals"
	harnesshttp "github.com/thehydroimpulse/harness-demo/harness/http"
	"github.com/thehydroimpulse/harness-demo/harness/local"
	"github.com/thehydroimpulse/harness-demo/v8/host"
	"github.com/thehydroimpulse/harness-demo/v8/suites"
)

// TestEvals replays a suite and runs it live from the app, where the live
// model is the suite's held replies, and reads both back.
func TestEvals(t *testing.T) {
	live, err := suites.HeldReplies("collab", nil)
	if err != nil {
		t.Fatal(err)
	}
	reports := &local.Journal{}
	e := &host.Evals{Suites: []string{"collab"}, Live: live, MaxCost: 1_000_000, Reports: reports}
	server := httptest.NewServer(e.Handler())
	defer server.Close()

	replay := start(t, server.URL, "replay")
	if replay.Verdict == nil || !replay.Verdict.Passed || !replay.HasRuns {
		t.Errorf("replay verdict %+v", replay.Verdict)
	}
	var tree harnesshttp.Tree
	get(t, server.URL+"/evals/collab/"+replay.ID+"/runs/"+string(replay.Results[0].Scope), &tree)
	if len(tree.Scopes) == 0 || tree.Scopes[0].ID != replay.Results[0].Scope || len(tree.Scopes[0].Ops) == 0 {
		t.Errorf("tree of %s: %+v", replay.Results[0].Scope, tree)
	}

	run := start(t, server.URL, "live")
	if run.Total().Passed == 0 {
		t.Errorf("live run passed none: %+v", run.Scores)
	}
	records, err := reports.Records(t.Context(), harness.Query{Kind: evals.ReportKind})
	if err != nil || len(records) != 1 || records[0].ID != run.RecordID() || records[0].Person != "person-1" {
		t.Fatalf("kept %+v, %v", records, err)
	}

	var index host.Index
	get(t, server.URL+"/evals", &index)
	if len(index.Suites) != 1 || index.Suites[0].KeptReport == nil || index.Suites[0].Cases == 0 {
		t.Errorf("suites %+v", index.Suites)
	}
	if len(index.Reports) != 2 || index.Reports[0].ID != run.ID || index.Reports[0].Results != nil {
		t.Errorf("reports %+v", index.Reports)
	}

	// A host that starts again reads the live report from its record.
	again := httptest.NewServer((&host.Evals{Suites: []string{"collab"}, Reports: reports}).Handler())
	defer again.Close()
	var kept host.Entry
	get(t, again.URL+"/evals/collab/"+run.ID, &kept)
	if kept.Mode != host.LiveMode || len(kept.Results) != len(run.Results) || kept.Verdict == nil || kept.HasRuns {
		t.Errorf("kept entry %+v", kept)
	}
	if code := status(t, again.URL+"/evals/collab/"+run.ID+"/runs/"+string(run.Results[0].Scope)); code != http.StatusNotFound {
		t.Errorf("runs of a kept report: %d", code)
	}
}

func start(t *testing.T, url, mode string) host.Entry {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/evals/collab?mode="+mode, nil)
	req.Header.Set(host.PersonHeader, "person-1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var entry host.Entry
	if err := json.NewDecoder(res.Body).Decode(&entry); err != nil || res.StatusCode != http.StatusAccepted {
		t.Fatalf("start %s: %d %v", mode, res.StatusCode, err)
	}
	_ = res.Body.Close()
	if !entry.IsRunning || len(entry.Results) == 0 {
		t.Fatalf("started %+v", entry)
	}
	for deadline := time.Now().Add(10 * time.Second); entry.IsRunning; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s still runs", entry.ID)
		}
		var next host.Entry
		get(t, url+"/evals/collab/"+entry.ID, &next)
		entry = next
	}
	if entry.Reason != "" || len(entry.Waiting) != 0 {
		t.Fatalf("%s ended: %s, waiting %v", entry.ID, entry.Reason, entry.Waiting)
	}
	return entry
}

func get(t *testing.T, url string, v any) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d", url, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, url string) int {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}
