package connections_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// peerHost is a name the test server's certificate covers, answered with loopback by the test resolver.
const (
	peerHost  = "example.com"
	driverMCP = "mcp"
)

func loaded(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// tlsServer starts an HTTPS server on loopback with the given TLS limits and returns it with a fence that reaches it
// under the peer host name and records into its own recorder.
func tlsServer(t *testing.T, config *tls.Config) (*httptest.Server, connections.Fence, *transit.FileRecorder) {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	server.TLS = config
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	recorder := transit.NewFileRecorder("")
	fence := connections.OpenLoopbackForTests(connections.Fence{
		Resolver: vendortest.NewResolver().Answer(peerHost, "127.0.0.1"), Roots: roots, Agreements: recorder,
	})
	return server, fence, recorder
}

func at(t *testing.T, server *httptest.Server, path string) string {
	t.Helper()
	address, _ := url.Parse(server.URL)
	return "https://" + peerHost + ":" + address.Port() + path
}

// callOver makes one call and returns the TLS state and status of its answer.
func callOver(transport http.RoundTripper, address string) (*tls.ConnectionState, int, error) {
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, address, http.NoBody)
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return nil, 0, err
	}
	_ = response.Body.Close()
	return response.TLS, response.StatusCode, nil
}

// AC-35: a peer client built through the Baori fence fails when the other side offers only TLS 1.2.
func TestAC35ABaoriTransportFailsAgainstATLS12OnlyPeer(t *testing.T) {
	server, fence, recorder := tlsServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}) //nolint:gosec // the old peer
	transport, err := fence.BaoriTransport("peer", loaded(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := callOver(transport, at(t, server, "/")); err == nil {
		t.Fatal("a Baori connection agreed with a TLS 1.2-only peer")
	}
	baori, _ := fence.ForBaori(loaded(t))
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"peer": {Driver: driverMCP, Hosts: []string{peerHost}},
	}}
	exact := table.Exact("peer", baori, 0, connections.Server{
		Scheme: "https", Host: peerHost,
		Port: portOf(t, server),
	})
	if _, _, err := callOver(exact, at(t, server, "/")); err == nil {
		t.Fatal("a peer call through the Baori fence agreed with a TLS 1.2-only peer")
	}
	if list, _ := recorder.List(); len(list) != 0 {
		t.Errorf("a failed handshake was recorded: %+v", list)
	}
}

func portOf(t *testing.T, server *httptest.Server) int {
	t.Helper()
	address, _ := url.Parse(server.URL)
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// AC-36: a Baori connection through the fence completes on TLS 1.3 with X25519MLKEM768, read from the connection
// state of the answer, and is recorded as a Baori one.
func TestAC36ABaoriTransportAgreesTLS13AndX25519MLKEM768(t *testing.T) {
	s := loaded(t)
	listener, err := transit.ServerForBaori(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	server, fence, recorder := tlsServer(t, listener)
	transport, err := fence.BaoriTransport("peer", s)
	if err != nil {
		t.Fatal(err)
	}
	state, _, err := callOver(transport, at(t, server, "/"))
	if err != nil {
		t.Fatalf("the Baori connection failed: %v", err)
	}
	if state.Version != tls.VersionTLS13 || state.CurveID != tls.X25519MLKEM768 {
		t.Fatalf("agreed %s with %s", tls.VersionName(state.Version), state.CurveID)
	}
	list, _ := recorder.List()
	if len(list) != 1 || list[0].Class != transit.ClassBaori || list[0].Destination != peerHost ||
		list[0].Summary() != "TLS 1.3, post-quantum (X25519MLKEM768)" {
		t.Errorf("recorded %+v", list)
	}
}

func TestABaoriTransportNeedsTheSuite(t *testing.T) {
	if _, err := (connections.Fence{}).BaoriTransport("peer", nil); err == nil {
		t.Error("a Baori transport without the suite was built")
	}
}

// AC-38: a connector's call to a vendor on TLS 1.2 still works through the vendor fence, and the agreement is
// recorded as "TLS 1.2, no post-quantum".
func TestAC38AConnectorCallToATLS12VendorWorksAndIsRecorded(t *testing.T) {
	server, fence, recorder := tlsServer(t, &tls.Config{MaxVersion: tls.VersionTLS12}) //nolint:gosec // the old peer
	address := at(t, server, "/mcp")
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		"crm": {Driver: driverMCP, Hosts: []string{peerHost}, Settings: map[string]any{"url": address}},
	}}
	state, status, err := callOver(table.Network("crm", fence, 1<<10), address)
	if err != nil || status != http.StatusOK || state.Version != tls.VersionTLS12 {
		t.Fatalf("the vendor call on TLS 1.2 failed: %v", err)
	}
	list, _ := recorder.List()
	if len(list) != 1 || list[0].Class != transit.ClassVendor || list[0].Summary() != "TLS 1.2, no post-quantum" {
		t.Errorf("recorded %+v", list)
	}
}

// AC-38: a mail connection's TLS handshake records what it agreed, as a vendor.
func TestAC38AMailHandshakeIsRecordedAsAVendor(t *testing.T) {
	fixture := vendortest.NewMail(465,
		vendortest.MailScript{SMTP: connections.TLSImplicit, IMAP: connections.TLSImplicit}, mailHost)
	fence, _ := mailFence(fixture, vendortest.NewResolver().Answer(mailHost, "203.0.113.25"))
	recorder := transit.NewFileRecorder("")
	fence.Agreements = recorder
	table := mailTable()
	secured, err := table.DialTLS(context.Background(), fence, mailConn, table.Connections[mailConn].Mail.SMTP)
	if err != nil {
		t.Fatal(err)
	}
	_ = secured.Close()
	fixture.Wait()
	list, _ := recorder.List()
	if len(list) != 1 || list[0].Destination != mailHost || list[0].Class != transit.ClassVendor {
		t.Errorf("recorded %+v", list)
	}
	if fence.Recorder() != transit.Recorder(recorder) || (connections.Fence{}).Recorder() != transit.Shared() {
		t.Error("the fence does not name the recorder it records into")
	}
}

// vendorConstructor is a call that builds a vendor connection: the fence's Transport or the vendor TLS setting.
var vendorConstructor = regexp.MustCompile(`\.Transport\(|transit\.Vendor\(|MinVersion:\s*tls\.VersionTLS12`)

// FR-21 (C12): the peers and callers/egret packages never reach the vendor constructor; their transport comes from
// the caller, who builds it through the Baori fence.
func TestPeersAndEgretCallersNeverReachTheVendorConstructor(t *testing.T) {
	for _, root := range []string{"../peers", "../callers/egret"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			body, err := os.ReadFile(path) //nolint:gosec // a source file of this repository
			if err != nil {
				return err
			}
			if found := vendorConstructor.Find(body); found != nil {
				t.Errorf("%s reaches the vendor constructor (%s); build it through connections.Fence.ForBaori", path,
					found)
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
}
