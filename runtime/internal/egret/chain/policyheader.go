package chain

import "net/http"

// PolicyDigestHeader is the header every runtime road reply names the digest of the policy this server holds in, read
// when the reply's status is written, so a reply to the policy route names the policy it just put in force. It is
// absent while the server holds none.
const PolicyDigestHeader = "Baori-Policy-Digest"

// NamingPolicy puts the policy digest header on every reply of next.
func NamingPolicy(store PolicyStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&naming{ResponseWriter: w, store: store}, r)
	})
}

// naming is a response writer that names the policy in force once, just before the status goes out.
type naming struct {
	http.ResponseWriter
	store PolicyStore
	done  bool
}

func (n *naming) WriteHeader(status int) {
	n.name()
	n.ResponseWriter.WriteHeader(status)
}

func (n *naming) Write(raw []byte) (int, error) {
	n.name()
	return n.ResponseWriter.Write(raw)
}

// Unwrap gives the writer underneath, so http.ResponseController reaches its deadlines.
func (n *naming) Unwrap() http.ResponseWriter { return n.ResponseWriter }

func (n *naming) name() {
	if n.done {
		return
	}
	n.done = true
	if current, found, err := n.store.Current(); err == nil && found {
		n.ResponseWriter.Header().Set(PolicyDigestHeader, current.Digest)
	}
}

// ServerHeader is the header every runtime road reply names this server's id in: the server fingerprint the connector
// prints, as 64 lowercase hex characters. baori policy:send records it and baori release puts it in the desired state.
const ServerHeader = "Baori-Server"

// NamingServer puts this server's id on every reply of next, set before next runs. A nil id, or an empty one while the
// server has made no key yet, names none.
func NamingServer(id func() string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id != nil {
			if server := id(); server != "" {
				w.Header().Set(ServerHeader, server)
			}
		}
		next.ServeHTTP(w, r)
	})
}
