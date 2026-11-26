package sources

import (
	"io"
	"net/http"
	"time"
)

// bodyOf is the upload body as the store reads it: cut at the size the release declares, so a chunked body is
// refused with body-too-large past it as a Content-Length one is before it starts, and given read deadlines, so a
// body that sends nothing for the idle time, or runs slower than MinRate, is cut off and leaves nothing.
func (h Handler) bodyOf(w http.ResponseWriter, r *http.Request, size int64) io.Reader {
	idle := h.Idle
	if idle <= 0 {
		idle = ReadIdle
	}
	end := time.Now().Add(time.Minute + time.Duration(size/MinRate)*time.Second)
	control := http.NewResponseController(w)
	return &capped{r: r.Body, left: size, limit: size, before: func() {
		_ = control.SetReadDeadline(earlier(time.Now().Add(idle), end))
	}}
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// capped reads at most limit bytes and answers an *http.MaxBytesError when the body holds more. before runs ahead of
// every read.
type capped struct {
	r      io.Reader
	left   int64
	limit  int64
	before func()
}

func (c *capped) Read(p []byte) (int, error) {
	c.before()
	if c.left <= 0 {
		var one [1]byte
		n, err := c.r.Read(one[:])
		if n > 0 {
			return 0, &http.MaxBytesError{Limit: c.limit}
		}
		return 0, err
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err
}
