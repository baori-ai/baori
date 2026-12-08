package report

import (
	"context"
	"encoding/json"
	"net/http"
)

// Handler serves the report read-only: GET (and HEAD) answer the report, anything else is refused with 405. It
// writes nothing to disk and sends no key material. When the report cannot be built it answers 503 with one plain
// sentence and no detail, since the cause may name a key id the caller has no need of.
func Handler(build func(context.Context) (Report, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "The crypto report is read-only; use GET.", http.StatusMethodNotAllowed)
			return
		}
		got, err := build(req.Context())
		if err != nil {
			http.Error(w, "The crypto report is not available right now; check the Baori logs.",
				http.StatusServiceUnavailable)
			return
		}
		body, err := json.Marshal(got)
		if err != nil {
			http.Error(w, "The crypto report is not available right now; check the Baori logs.",
				http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	})
}
