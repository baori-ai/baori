package connector

import (
	"net/http"
)

// signed is the transport of an mcp connection that signs in: every request gets the connection's credential from
// its sign-in, the key as it is, a minted token, or the run's person's token, before it leaves through the fence.
type signed struct {
	signIn *SignIn
	next   http.RoundTripper
}

func (s signed) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Del("Authorization")
	if err := s.signIn.Sign(request); err != nil {
		return nil, err
	}
	return s.next.RoundTrip(request)
}

// signedTransport wraps the fenced network of an mcp connection with its sign-in, when the connection declares one.
// A token is minted through the same fenced network, so it is asked for and sent only to the connection's hosts.
func signedTransport(source Source, name string, network http.RoundTripper) (http.RoundTripper, error) {
	if source.Table.Connections[name].SignIn == nil {
		return network, nil
	}
	doer := &http.Client{
		Transport:     network,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	signIn, err := NewSignIn(source, name, doer, nil)
	if err != nil {
		return nil, err
	}
	return signed{signIn: signIn, next: network}, nil
}
