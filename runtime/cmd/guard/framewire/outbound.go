package framewire

import (
	"crypto/x509"
	"fmt"
	"net/http"
	"os"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/peers/outbound"
)

// maxPeerReply is the most of a callee's reply the guard reads.
const maxPeerReply = 1 << 20

// Seam is the outbound side of calls between agents for connector.Live: the tools of agent connections, signed with
// this runtime's key and checked against the same list the inbound route serves. With no calls set up it refuses
// every agent tool, so none is ever sent unsigned.
func (p *Peers) Seam(table *connections.Table) *outbound.Seam {
	seam := &outbound.Seam{Table: table}
	if p == nil {
		return seam
	}
	fence, err := baoriFence(p.roots)
	if err != nil {
		return seam // no Network: every agent tool is refused rather than sent below the suite (C12)
	}
	seam.List, seam.Environment, seam.Key = p.list, p.environment, p.signer
	seam.Network = func(name string, server connections.Server) http.RoundTripper {
		return table.Exact(name, fence, maxPeerReply, server)
	}
	return seam
}

// baoriFence is the fence of a call to another Baori agent, declared by the caller (C12): TLS 1.3 only with the
// suite's key exchange, never the vendor settings.
func baoriFence(roots *x509.CertPool) (connections.Fence, error) {
	s, err := suite.Load()
	if err != nil {
		return connections.Fence{}, err
	}
	return connections.Fence{Roots: roots}.ForBaori(s)
}

// rootsOf reads the extra certificates the guard trusts for a callee's HTTPS front door, beside the system's. An unset
// path trusts the system's alone.
func rootsOf(path string) (*x509.CertPool, error) {
	if path == "" {
		return nil, nil
	}
	pem, err := os.ReadFile(path) //nolint:gosec // a path the operator sets in the guard's environment
	if err != nil {
		return nil, fmt.Errorf("framewire: %s: %w", PeersRoots, err)
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("framewire: %s holds no PEM certificate", PeersRoots)
	}
	return roots, nil
}
