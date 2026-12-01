package host

import (
	"errors"
	"net/http"

	"github.com/thehydroimpulse/harness-demo/v8/views"
)

// Views serves the view each name serves (views.Library) at
// GET /views/{name}, as an ES module. glud.app loads it into a view's
// worker.
type Views struct {
	Library *views.Library
}

func (v Views) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	script, err := v.Library.Script(r.Context(), r.PathValue("name"))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, views.ErrNoView) {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "text/javascript")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(script))
}
