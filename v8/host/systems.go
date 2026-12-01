package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/thehydroimpulse/harness-demo/glud"
	"github.com/thehydroimpulse/harness-demo/v8/systems"
)

// Systems runs systems for glud's backtests, which hold the closes and the
// trading. A system that doesn't compile is a 400 with a *glud.SystemError
// as JSON. POST /systems/targets streams the targets as the system decides
// them, as JSON lines of {"target": ...}, and a system that throws, returns
// weights it may not or runs past Timeout ends the lines with
// {"error": ...}.
type Systems struct{ Timeout time.Duration }

// maxSystemRequest is the largest request body Systems reads, in bytes.
const maxSystemRequest = 64 << 20

// flushTargets is how many targets Systems writes before it flushes them.
const flushTargets = 50

type systemRequest struct {
	Source      string                     `json:"source"`
	Daily       map[glud.Ticker][]glud.Bar `json:"daily"`
	TradePrices map[glud.Ticker][]glud.Bar `json:"trade_prices"`
}

// systemLine is one line of the targets stream.
type systemLine struct {
	Target *glud.Target      `json:"target,omitempty"`
	Error  *glud.SystemError `json:"error,omitempty"`
}

func (s Systems) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /systems/settings", func(w http.ResponseWriter, r *http.Request) {
		_, system, ok := s.read(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), s.Timeout)
		defer cancel()
		settings, err := system.Settings(ctx)
		if err != nil {
			refuse(w, err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})
	mux.HandleFunc("POST /systems/targets", func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		in, system, ok := s.read(w, r)
		if !ok {
			return
		}
		compiled := time.Since(started)
		ctx, cancel := context.WithTimeout(r.Context(), s.Timeout)
		defer cancel()
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		enc := json.NewEncoder(w)
		flusher, _ := w.(http.Flusher)
		written := 0
		for target, err := range system.Targets(ctx, in.Daily, in.TradePrices) {
			if err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					err = fmt.Errorf("system ran past %s", s.Timeout)
				}
				_ = enc.Encode(systemLine{Error: asSystemError(err)})
				break
			}
			if enc.Encode(systemLine{Target: &target}) != nil {
				return
			}
			if written++; written%flushTargets == 0 && flusher != nil {
				flusher.Flush()
			}
		}
		slog.Info("system targets", "funds", len(in.Daily), "targets", written, "read_compile_ms", compiled.Milliseconds(), "ms", time.Since(started).Milliseconds())
	})
	return mux
}

// read reads a request and compiles its system, or refuses it.
func (s Systems) read(w http.ResponseWriter, r *http.Request) (systemRequest, systems.System, bool) {
	var in systemRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSystemRequest)).Decode(&in); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return in, systems.System{}, false
	}
	system, err := systems.Compile("system", in.Source)
	if err != nil {
		refuse(w, err)
		return in, systems.System{}, false
	}
	return in, system, true
}

// refuse writes err as a 400 with the system's error as JSON.
func refuse(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, asSystemError(err))
}

// asSystemError is err as a *glud.SystemError, with its text as the message
// when it is another error.
func asSystemError(err error) *glud.SystemError {
	var se *glud.SystemError
	if errors.As(err, &se) {
		return se
	}
	return &glud.SystemError{Message: err.Error()}
}
