package egressproxy

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

// caEvent is the log event the proxy publishes its per-build CA certificate under, so the builder can trust it.
const caEvent = "builder-proxy-ca"

// caLifetime is how long a per-build CA and its leaf stay valid: longer than any build may run, and short enough
// that a leaked certificate is soon worthless.
const caLifetime = 2 * time.Hour

// ErrCADestroyed is returned when a leaf is asked of a CA whose key the build's end destroyed.
var ErrCADestroyed = errors.New("the build's CA key was destroyed when the build ended")

// ErrNotRegistry is returned when a TLS client names a server other than the package registry.
var ErrNotRegistry = errors.New("the build named a server other than the package registry")

// CA is one build's certificate authority. Its private key lives in this process's memory only: it is never
// marshalled, written or logged, it can sign a leaf for the registry host alone (the certificate carries that name
// constraint), and Destroy drops it when the build ends.
type CA struct {
	host string
	cert *x509.Certificate
	der  []byte
	mu   sync.Mutex
	key  *ecdsa.PrivateKey
	leaf *tls.Certificate
}

// NewCA makes a fresh CA for one build that may sign only for host, the registry's name without its port.
func NewCA(host string, now time.Time) (*CA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("making the build's CA key: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "baori build CA for " + host},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(caLifetime),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true,
		MaxPathLenZero: true, PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{host},
	}
	cert, err := sign(template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return &CA{host: host, cert: cert, der: cert.Raw, key: key}, nil
}

// sign signs template under parent with key, for the public key pub, and reads the certificate back.
func sign(template, parent *x509.Certificate, pub any, key *ecdsa.PrivateKey) (*x509.Certificate, error) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, pub, key)
	if err != nil {
		return nil, fmt.Errorf("signing the certificate for %s: %w", template.Subject.CommonName, err)
	}
	return x509.ParseCertificate(der)
}

// serial is a random 128-bit certificate serial number; a nil one makes signing fail.
func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	return n
}

// PEM is the CA's certificate, the only part of it that leaves the proxy.
func (c *CA) PEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.der})
}

// Certificate is the CA's parsed certificate.
func (c *CA) Certificate() *x509.Certificate {
	return c.cert
}

// Leaf gives the registry host's certificate, signed by this CA on first use and kept for the build.
func (c *CA) Leaf(now time.Time) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == nil {
		return nil, ErrCADestroyed
	}
	if c.leaf != nil {
		return c.leaf, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("making the registry leaf key: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: c.host}, DNSNames: []string{c.host},
		NotBefore: now.Add(-time.Minute), NotAfter: c.cert.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leaf, err := sign(template, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, err
	}
	c.leaf = &tls.Certificate{Certificate: [][]byte{leaf.Raw, c.der}, PrivateKey: key}
	return c.leaf, nil
}

// Destroy drops the CA's private key and its leaf, zeroing the key's scalar first, so nothing can be signed for the
// build after it ends.
func (c *CA) Destroy() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != nil && c.key.D != nil { //nolint:staticcheck // zeroing the scalar is the point
		c.key.D.SetInt64(0) //nolint:staticcheck // zeroing the scalar is the point
	}
	c.key, c.leaf = nil, nil
}

// destroyed reports whether Destroy ran.
func (c *CA) destroyed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.key == nil
}

// caLine is the log line the CA's certificate is published under.
type caLine struct {
	Event string `json:"event"`
	Cert  string `json:"cert"`
}

// CALine is the one JSON log line that publishes a CA certificate in PEM.
func CALine(certPEM []byte) []byte {
	line, _ := json.Marshal(caLine{Event: caEvent, Cert: string(certPEM)})
	return append(line, '\n')
}

// CAFromLog reads the CA certificate the proxy published in its log, in PEM. It gives nil when the log holds no
// line with a certificate that parses as a CA.
func CAFromLog(log []byte) []byte {
	for line := range bytes.SplitSeq(log, []byte("\n")) {
		var read caLine
		if json.Unmarshal(line, &read) != nil || read.Event != caEvent {
			continue
		}
		block, rest := pem.Decode([]byte(read.Cert))
		if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
			continue
		}
		if cert, err := x509.ParseCertificate(block.Bytes); err == nil && cert.IsCA {
			return pem.EncodeToMemory(block)
		}
	}
	return nil
}

// registryName is the registry's host name without its port.
func registryName(registry string) string {
	host, _, found := strings.Cut(registry, ":")
	if !found {
		return registry
	}
	return host
}
