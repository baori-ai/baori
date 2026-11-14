package worker

import "net/http"

// Over gives a client of a worker reached through a transport, such as an in-memory one on fake time.
func Over(base string, transport http.RoundTripper) *Client {
	made := New(base)
	made.http.Transport = transport
	return made
}
