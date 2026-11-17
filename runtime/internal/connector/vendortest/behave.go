package vendortest

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// IdempotencyHeader is the header the fixture reads an idempotency key from.
const IdempotencyHeader = "Idempotency-Key"

// Answer is how the fixture answers one request.
type Answer struct {
	// Status is the status sent, 200 when zero.
	Status int
	// Body is the body sent.
	Body string
	// Header holds headers sent with the answer.
	Header map[string]string
	// Delay is how long the fixture waits before it answers, or before it drops.
	Delay time.Duration
	// Execute carries the vendor's action out, once per idempotency key.
	Execute bool
	// Drop closes the connection without an answer, after the action when Execute is set.
	Drop bool
	// Size sends a body of this many bytes instead of Body.
	Size int
	// Chunked sends the sized body with no Content-Length, in pieces.
	Chunked bool
	// Reflect sends back the request's Authorization header inside the body.
	Reflect bool
	// Location redirects to this address with a 302.
	Location string
	// Busy sends this answer even for a key already carried out, as a vendor does while that key is in progress.
	Busy bool
}

func (a Answer) status() int {
	if a.Location != "" {
		return http.StatusFound
	}
	if a.Status == 0 {
		return http.StatusOK
	}
	return a.Status
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	seen := Seen{
		Method: r.Method, Host: r.Host, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body,
	}
	answer := s.next(seen)
	if answer.Delay > 0 {
		timer := time.NewTimer(answer.Delay)
		select {
		case <-timer.C:
		case <-r.Context().Done():
			timer.Stop()
			drop(w)
			return
		}
	}
	status, text := s.execute(r.Header.Get(IdempotencyHeader), answer)
	if answer.Drop {
		drop(w)
		return
	}
	for name, value := range answer.Header {
		w.Header().Set(name, value)
	}
	if answer.Location != "" {
		w.Header().Set("Location", answer.Location)
	}
	if answer.Reflect {
		text += r.Header.Get("Authorization")
	}
	if answer.Size > 0 {
		sized(w, status, answer)
		return
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text) //nolint:gosec // a fixture answer, never shown in a browser
}

func drop(w http.ResponseWriter) {
	hijacker, _ := w.(http.Hijacker)
	connection, _, err := hijacker.Hijack()
	if err == nil {
		_ = connection.Close()
	}
}

func sized(w http.ResponseWriter, status int, answer Answer) {
	w.Header().Set("Content-Type", "application/json")
	if !answer.Chunked {
		w.Header().Set("Content-Length", strconv.Itoa(answer.Size))
	}
	w.WriteHeader(status)
	piece := 1 << 10
	for left := answer.Size; left > 0; left -= piece {
		_, _ = io.WriteString(w, strings.Repeat("a", min(piece, left)))
		if flusher, ok := w.(http.Flusher); ok && answer.Chunked {
			flusher.Flush()
		}
	}
}
