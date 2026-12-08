// Package transit builds the TLS settings for connections (FR-53). A Baori or Egret destination gets TLS 1.3 only
// with the suite's post-quantum key exchange; a vendor destination keeps today's settings, because the vendor
// chooses. The caller declares the class; it is never guessed from a host name. guard.go holds Check, and
// observed.go holds Observe and the FileRecorder that records what each connection really agreed.
package transit

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// Class is the destination class the caller declares.
type Class string

// The destination classes. An unknown destination is a vendor one, and is recorded.
const (
	ClassBaori  Class = "baori"
	ClassVendor Class = "vendor"
)

// Agreement is what one connection really agreed: never a key or a certificate.
type Agreement struct {
	Destination string
	Class       Class
	TLSVersion  string
	KeyExchange string
	PostQuantum bool
	At          time.Time
}

// Recorder keeps agreements for the crypto report.
type Recorder interface {
	Record(Agreement)
}

// curveOf maps the suite's transit.keyExchange names to Go's TLS key exchanges.
func curveOf(name string) (tls.CurveID, bool) {
	if name == "x25519-mlkem768" {
		return tls.X25519MLKEM768, true
	}
	return 0, false
}

func baoriCurves(s *suite.Suite) ([]tls.CurveID, error) {
	if s == nil {
		return nil, errors.New("the transit job needs the crypto suite; load it before building a Baori connection")
	}
	curve, ok := curveOf(s.Transit.KeyExchange)
	if !ok {
		return nil, fmt.Errorf("the transit job does not know the key exchange %s; use one the suite names",
			s.Transit.KeyExchange)
	}
	return []tls.CurveID{curve}, nil
}

// ForBaori is the client setting for a Baori or Egret destination: TLS 1.3 only and the suite's key exchange only.
func ForBaori(s *suite.Suite, roots *x509.CertPool) (*tls.Config, error) {
	preferences, err := baoriCurves(s)
	if err != nil {
		return nil, err
	}
	return &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13, CurvePreferences: preferences}, nil
}

// ServerForBaori is the listener setting for Baori and Egret callers: TLS 1.3 only and the same key exchange.
func ServerForBaori(s *suite.Suite, certs []tls.Certificate) (*tls.Config, error) {
	preferences, err := baoriCurves(s)
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: certs, MinVersion: tls.VersionTLS13, CurvePreferences: preferences}, nil
}

// Vendor is the client setting for a vendor destination, as today: TLS 1.2 or newer, Go's default key exchanges.
func Vendor(roots *x509.CertPool) *tls.Config {
	return &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
}
