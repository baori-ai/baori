package postgres_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

// authority is a CA made for one test, with the PEM of its certificate.
type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
}

func newAuthority(t *testing.T, name string) authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return authority{cert: cert, key: key, pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

// leaf is a server certificate for 127.0.0.1 the authority signs.
func (a authority) leaf(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "run-database"},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// tlsPostgres is a fake Postgres server that answers the SSLRequest with S, then completes a TLS handshake with the
// certificate it holds and hangs up. It counts the connections it took and the handshakes that completed.
type tlsPostgres struct {
	address    string
	accepted   atomic.Int32
	handshakes atomic.Int32
}

func serveTLSPostgres(t *testing.T, cert tls.Certificate) *tlsPostgres {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	fake := &tlsPostgres{address: listener.Addr().String()}
	config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			fake.accepted.Add(1)
			go fake.answer(conn, config)
		}
	}()
	return fake
}

func (f *tlsPostgres) answer(conn net.Conn, config *tls.Config) {
	defer func() { _ = conn.Close() }()
	request := make([]byte, 8)
	if _, err := io.ReadFull(conn, request); err != nil {
		return
	}
	if _, err := conn.Write([]byte("S")); err != nil {
		return
	}
	if tls.Server(conn, config).HandshakeContext(context.Background()) == nil {
		f.handshakes.Add(1)
	}
}

func (f *tlsPostgres) url() string {
	return "postgres://baori:fake-password@" + f.address + "/defaultdb?sslmode=require&connect_timeout=2"
}

// @obligation AC-55
func TestAC55AStoreTrustingTheDatabaseCACompletesTLSWithAServerItSigns(t *testing.T) {
	ca := newAuthority(t, "managed-database-ca")
	server := serveTLSPostgres(t, ca.leaf(t))
	_, err := postgres.OpenTrusting(t.Context(), connection, server.url(), postgres.DefaultPool(), ca.pem)
	if !errors.Is(err, postgres.ErrUnreachable) || server.handshakes.Load() < 1 {
		t.Fatalf("got %v after %d handshakes, want the handshake done and the hang-up unreachable", err,
			server.handshakes.Load())
	}
}

// @obligation AC-55
func TestAC55AStoreTrustingTheDatabaseCARefusesAServerAnotherCASigns(t *testing.T) {
	ca, other := newAuthority(t, "managed-database-ca"), newAuthority(t, "someone-else")
	server := serveTLSPostgres(t, other.leaf(t))
	_, err := postgres.OpenTrusting(t.Context(), connection, server.url(), postgres.DefaultPool(), ca.pem)
	if err == nil || server.accepted.Load() < 1 || server.handshakes.Load() != 0 {
		t.Fatalf("got %v with %d handshakes, want the server's certificate refused", err, server.handshakes.Load())
	}
	if strings.Contains(err.Error(), "fake-password") {
		t.Fatalf("the refusal says the url: %v", err)
	}
}

// @obligation AC-55
func TestAC55ACACertificateSettingThatHoldsNoPEMIsRefusedBeforeAnyDial(t *testing.T) {
	server := serveTLSPostgres(t, newAuthority(t, "managed-database-ca").leaf(t))
	_, err := postgres.OpenTrusting(t.Context(), connection, server.url(), postgres.DefaultPool(), "not a certificate")
	if !errors.Is(err, postgres.ErrDatabaseCA) || !strings.Contains(err.Error(), postgres.DatabaseCASetting) ||
		server.accepted.Load() != 0 {
		t.Fatalf("got %v after %d connections, want the CA refused before any dial", err, server.accepted.Load())
	}
}

func TestAnUnreadableURLIsRefusedNamingOnlyTheConnectionWhenTrustingACA(t *testing.T) {
	ca := newAuthority(t, "managed-database-ca")
	_, err := postgres.OpenTrusting(t.Context(), connection, "postgres://ann:secret@db.example:port/shop",
		postgres.DefaultPool(), ca.pem)
	if err == nil || !strings.Contains(err.Error(), connection) || strings.Contains(err.Error(), "secret") {
		t.Fatalf("an unreadable url gave %v", err)
	}
}
