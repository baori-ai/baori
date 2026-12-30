// Package proxied names a caller that reached the guard through a proxy on the same machine. The proxy reaches the
// guard on the loopback, so the connection alone would make every caller it carries look local. It sets Header to the
// caller's own address instead, and the guard reads it only from a loopback connection: there it makes the call a
// remote one, counted under that address. Anyone can write the header, but writing it can only take local powers
// away, never give them. A client on the loopback can choose the address it is counted under, so any other proxy put
// on the guard's loopback must set or remove the header itself.
package proxied

import (
	"net/http"
	"net/netip"
)

// Header carries the address of the caller a proxy on the guard's own machine forwards.
const Header = "Baori-Caller-Address"

// KeyHeader carries a caller's guard key (Bearer <key>) through a proxy whose own sign-in takes the Authorization
// header, as the function address does with an AWS signature; the proxy hands it to the guard as Authorization.
const KeyHeader = "Baori-Authorization"

// HostHeader carries the domain the caller reached the proxy at, as the proxy itself knows it.
const HostHeader = "Baori-Caller-Host"

// Host gives the host the caller reached: the one a loopback proxy named beside the caller's address, else the
// request's own.
func Host(r *http.Request) string {
	named := r.Header.Get(HostHeader)
	if _, forwarded := Caller(r); !forwarded || named == "" {
		return r.Host
	}
	return named
}

// Caller gives the address a loopback proxy named for the request, and whether there is one. The header counts only
// on a loopback connection; from any other connection, or when it is not an address, it is ignored.
func Caller(r *http.Request) (netip.Addr, bool) {
	connection, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !connection.Addr().Unmap().IsLoopback() {
		return netip.Addr{}, false
	}
	named := r.Header.Get(Header)
	if named == "" {
		return netip.Addr{}, false
	}
	address, err := netip.ParseAddr(named)
	if err != nil {
		return netip.Addr{}, false
	}
	return address.Unmap(), true
}

// Marked says whether the request carries the header at all, so a loopback connection carrying it is never treated as
// local, even when the address it names cannot be read.
func Marked(r *http.Request) bool {
	_, there := r.Header[http.CanonicalHeaderKey(Header)]
	return there
}
