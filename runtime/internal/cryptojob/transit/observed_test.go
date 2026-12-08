package transit

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	peerName = "peer.baori.test"
	tls13    = "TLS 1.3"
	aTest    = "a.test"
)

// pair is a self-signed certificate for the peer name and the roots that trust it.
func pair(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: peerName}, DNSNames: []string{peerName},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, roots
}

// handshake runs one TLS handshake on loopback between the two settings and returns the client's state, or the first
// error either side met.
func handshake(t *testing.T, server, client *tls.Config) (tls.ConnectionState, error) {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", server)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	served := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			served <- err
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		secured, _ := conn.(*tls.Conn)
		served <- secured.HandshakeContext(context.Background())
	}()
	client = client.Clone()
	client.ServerName = peerName
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: client}
	conn, err := dialer.DialContext(context.Background(), "tcp", listener.Addr().String())
	if err != nil {
		return tls.ConnectionState{}, errors.Join(err, <-served)
	}
	defer func() { _ = conn.Close() }()
	if err := <-served; err != nil {
		return tls.ConnectionState{}, err
	}
	secured, _ := conn.(*tls.Conn)
	return secured.ConnectionState(), nil
}

// AC-35: a Baori client refuses a peer that offers only TLS 1.2, and a Baori listener refuses a misclassified
// client that offers only TLS 1.2.
func TestAC35ABaoriConnectionFailsWhenTheOtherSideOffersOnlyTLS12(t *testing.T) {
	s := shipped(t)
	certificate, roots := pair(t)
	client, _ := ForBaori(s, roots)
	//nolint:gosec // the old peer
	old := &tls.Config{Certificates: []tls.Certificate{certificate}, MaxVersion: tls.VersionTLS12}
	if _, err := handshake(t, old, client); err == nil {
		t.Error("a Baori client agreed with a TLS 1.2-only peer")
	}
	server, _ := ServerForBaori(s, []tls.Certificate{certificate})
	misclassified := &tls.Config{RootCAs: roots, MaxVersion: tls.VersionTLS12} //nolint:gosec // the old client
	if _, err := handshake(t, server, misclassified); err == nil {
		t.Error("a Baori listener agreed with a TLS 1.2-only client")
	}
	classic := &tls.Config{RootCAs: roots, CurvePreferences: []tls.CurveID{tls.X25519}}
	if _, err := handshake(t, server, classic); err == nil {
		t.Error("a Baori listener agreed without the suite's post-quantum key exchange")
	}
}

// AC-36: a Baori connection completes on TLS 1.3 with X25519MLKEM768, read from the connection state.
func TestAC36ABaoriConnectionAgreesTLS13AndX25519MLKEM768(t *testing.T) {
	s := shipped(t)
	certificate, roots := pair(t)
	client, _ := ForBaori(s, roots)
	server, _ := ServerForBaori(s, []tls.Certificate{certificate})
	recorder := NewFileRecorder("")
	state, err := handshake(t, server, Watch(client, ClassBaori, recorder))
	if err != nil {
		t.Fatalf("the Baori handshake failed: %v", err)
	}
	if state.Version != tls.VersionTLS13 || state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("agreed %s with %s", tls.VersionName(state.Version), state.CurveID)
	}
	agreements, err := recorder.List()
	if err != nil || len(agreements) != 1 {
		t.Fatalf("recorded %v, %v", agreements, err)
	}
	got := agreements[0]
	if got.Destination != peerName || got.Class != ClassBaori || !got.PostQuantum ||
		got.Summary() != "TLS 1.3, post-quantum (X25519MLKEM768)" {
		t.Errorf("recorded %+v as %q", got, got.Summary())
	}
}

// AC-38: a vendor on TLS 1.2 still works through the vendor setting, and the agreement is recorded as
// "TLS 1.2, no post-quantum" in the state folder, where another process reads it.
func TestAC38AVendorOnTLS12WorksAndIsRecordedAsNoPostQuantum(t *testing.T) {
	certificate, roots := pair(t)
	dir := t.TempDir()
	recorder := NewFileRecorder(dir)
	//nolint:gosec // the old peer
	old := &tls.Config{Certificates: []tls.Certificate{certificate}, MaxVersion: tls.VersionTLS12}
	state, err := handshake(t, old, Watch(Vendor(roots), ClassVendor, recorder))
	if err != nil || state.Version != tls.VersionTLS12 {
		t.Fatalf("the vendor call on TLS 1.2 failed: %v", err)
	}
	read, err := NewFileRecorder(dir).List()
	if err != nil || len(read) != 1 {
		t.Fatalf("the state folder holds %v, %v", read, err)
	}
	if read[0].Summary() != "TLS 1.2, no post-quantum" || read[0].Class != ClassVendor || read[0].PostQuantum {
		t.Errorf("recorded %+v as %q", read[0], read[0].Summary())
	}
}

func TestObserveCountsAnUnknownClassAsAVendor(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.FixedZone("x", 3600))
	a := Observe("api.vendor.test", Class("guess"), tls.ConnectionState{
		Version: tls.VersionTLS13, CurveID: tls.X25519,
	}, now)
	if a.Class != ClassVendor || a.PostQuantum || a.KeyExchange != "X25519" || !a.At.Equal(now) ||
		a.At.Location() != time.UTC || a.Summary() != "TLS 1.3, no post-quantum" {
		t.Errorf("observed %+v as %q", a, a.Summary())
	}
	if b := Observe("x", ClassVendor, tls.ConnectionState{Version: tls.VersionTLS12}, now); b.KeyExchange != "" {
		t.Errorf("no key exchange was agreed yet, got %q", b.KeyExchange)
	}
}

func TestWatchKeepsAnEarlierCheckAndUsesTheSharedRecorder(t *testing.T) {
	certificate, roots := pair(t)
	refused := errors.New("refused by the earlier check")
	config := Vendor(roots)
	config.VerifyConnection = func(tls.ConnectionState) error { return refused }
	server := &tls.Config{Certificates: []tls.Certificate{certificate}}
	if _, err := handshake(t, server, Watch(config, ClassVendor, nil)); err == nil {
		t.Error("the earlier check was dropped")
	}
	memory := NewFileRecorder("")
	SetShared(memory)
	t.Cleanup(func() { SetShared(nil) })
	if _, err := handshake(t, server, Watch(nil, "", nil)); err == nil {
		t.Error("an empty setting must still check the certificate against the system roots")
	}
	if _, err := handshake(t, server, Watch(Vendor(roots), "", nil)); err != nil {
		t.Fatal(err)
	}
	if list, _ := memory.List(); len(list) != 1 || list[0].Class != ClassVendor {
		t.Errorf("the shared recorder holds %+v", list)
	}
	SetShared(nil)
	if Shared() == Recorder(memory) {
		t.Error("SetShared(nil) did not put back a memory recorder")
	}
}

func TestFileRecorderMergesAndWritesOnlyChanges(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	first := NewFileRecorder(dir)
	first.Record(Agreement{Destination: "b.test", Class: ClassVendor, TLSVersion: "TLS 1.2", At: at})
	second := NewFileRecorder(dir)
	second.Record(Agreement{Destination: aTest, Class: ClassBaori, TLSVersion: tls13, At: at})
	path := filepath.Join(dir, agreementsFile)
	stamp := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	second.Record(Agreement{Destination: aTest, Class: ClassBaori, TLSVersion: tls13, At: at.Add(time.Hour)})
	if info, _ := os.Stat(path); !info.ModTime().Equal(stamp) {
		t.Error("an unchanged agreement rewrote the file")
	}
	list, err := NewFileRecorder(dir).List()
	if err != nil || len(list) != 2 || list[0].Destination != aTest || list[1].Destination != "b.test" {
		t.Fatalf("listed %+v, %v", list, err)
	}
}

func TestFileRecorderReportsABrokenFileAndKeepsTheMemory(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, agreementsFile)
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileRecorder(dir).List(); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Errorf("a broken file was read: %v", err)
	}
	broken := NewFileRecorder(dir)
	broken.Record(Agreement{Destination: "c.test", TLSVersion: "TLS 1.2", At: at})
	if list, err := broken.List(); err == nil || len(list) != 1 {
		t.Errorf("a failed write was not reported with the memory kept: %v, %v", list, err)
	}
}

func TestFileRecorderReportsAFolderItCannotUse(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewFileRecorder(file)
	r.Record(Agreement{Destination: "x.test", TLSVersion: tls13, At: time.Now()})
	if _, err := r.List(); err == nil {
		t.Error("a folder that is a file was not reported")
	}
	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	r = NewFileRecorder(locked)
	r.Record(Agreement{Destination: "x.test", TLSVersion: tls13, At: time.Now()})
	if _, err := r.List(); err == nil && os.Geteuid() != 0 {
		t.Error("a folder that cannot be written was not reported")
	}
}
