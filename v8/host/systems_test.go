package host

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
)

func TestSystems(t *testing.T) {
	srv := httptest.NewServer(Systems{Timeout: 5 * time.Second}.Handler())
	defer srv.Close()
	const source = `export const universe = ["QQQ", "BIL"];
export default (at) => (at.close("QQQ") > at.sma("QQQ", 2) ? { QQQ: 1 } : { BIL: 1 });`
	post := func(path string, body any, out any) int {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if out != nil && resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode
	}

	var settings glud.SystemSettings
	if code := post("/systems/settings", map[string]any{"source": source}, &settings); code != http.StatusOK || len(settings.Universe) != 2 || !settings.Corridor.IsZero() {
		t.Fatalf("settings = %d %v", code, settings)
	}
	daily := map[glud.Ticker][]glud.Bar{}
	start := time.Date(2025, 1, 2, 0, 0, 0, 0, glud.NewYork)
	for i, c := range []string{"100", "101", "99"} {
		daily["QQQ"] = append(daily["QQQ"], glud.Bar{StartAt: start.AddDate(0, 0, i), Close: glud.Price{Dec: glud.MustDec(c)}})
		daily["BIL"] = append(daily["BIL"], glud.Bar{StartAt: start.AddDate(0, 0, i), Close: glud.Price{Dec: glud.MustDec("90")}})
	}
	lines := func(source string) ([]glud.Target, *glud.SystemError) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"source": source, "daily": daily})
		resp, err := http.Post(srv.URL+"/systems/targets", "application/json", strings.NewReader(string(b)))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("targets: %v %v", resp, err)
		}
		defer resp.Body.Close()
		var targets []glud.Target
		dec := json.NewDecoder(resp.Body)
		for dec.More() {
			var line systemLine
			if err := dec.Decode(&line); err != nil {
				t.Fatal(err)
			}
			if line.Error != nil {
				return targets, line.Error
			}
			targets = append(targets, *line.Target)
		}
		return targets, nil
	}
	targets, failure := lines(source)
	if failure != nil || len(targets) != 2 {
		t.Fatalf("targets = %v, %v", targets, failure)
	}
	if w := targets[0].Weights; w["QQQ"].Cmp(glud.DecOf(1)) != 0 {
		t.Errorf("first weights = %v", w)
	}
	if w := targets[1].Weights; w["BIL"].Cmp(glud.DecOf(1)) != 0 {
		t.Errorf("second weights = %v", w)
	}
	// Weights past 1 end the lines at their session, after the ones before.
	targets, failure = lines(`export const universe = ["QQQ", "BIL"];
export default (at) => (at.session > "2025-01-03" ? { QQQ: 1, BIL: 1 } : { QQQ: 1 });`)
	if len(targets) != 2 || failure == nil || failure.Session != glud.MustDate("2025-01-04") || failure.Line != 2 {
		t.Fatalf("targets = %v, %+v", targets, failure)
	}
	for _, bad := range []string{`export default (`, `export default () => ({ QQQ: 1 });`} {
		var refused glud.SystemError
		b, _ := json.Marshal(map[string]any{"source": bad})
		resp, err := http.Post(srv.URL+"/systems/settings", "application/json", strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(resp.Body).Decode(&refused)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || refused.Message == "" {
			t.Errorf("%q: %d %+v", bad, resp.StatusCode, refused)
		}
	}
}
