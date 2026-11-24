package wsclient_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// session is what the fake server does once it upgraded a connection.
type session func(t *testing.T, conn net.Conn, r *bufio.Reader)

// server is a fake WebSocket server: it upgrades every request, answering the key as RFC 6455 says unless accept is
// set, and runs the session on the connection.
func server(t *testing.T, secure bool, accept string, run session) *httptest.Server {
	t.Helper()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Sec-WebSocket-Version") != "13" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		if accept == "" {
			accept = wsclient.Accept(r.Header.Get("Sec-WebSocket-Key"))
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n"+
			"Connection: Upgrade\r\nSec-WebSocket-Accept: "+accept+"\r\n\r\n")
		run(t, conn, buffered.Reader)
	})
	var s *httptest.Server
	if secure {
		s = httptest.NewTLSServer(handler)
	} else {
		s = httptest.NewServer(handler)
	}
	t.Cleanup(s.Close)
	return s
}

func dial(t *testing.T, s *httptest.Server, path string) *wsclient.Conn {
	t.Helper()
	address := "ws" + strings.TrimPrefix(s.URL, "http") + path
	dialer := wsclient.Dialer{}
	if s.TLS != nil {
		dialer.TLS = s.Client().Transport.(*http.Transport).TLSClientConfig
	}
	conn, err := dialer.Dial(t.Context(), address, http.Header{"X-Proof": {"yes"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// echo answers each data frame with the same payload, unmasked, and records whether each frame came masked.
func echo(masked chan<- bool) session {
	return func(_ *testing.T, conn net.Conn, r *bufio.Reader) {
		for {
			head, err := r.Peek(2)
			if err != nil {
				return
			}
			masked <- head[1]&0x80 != 0
			frame, err := wsclient.ReadFrame(r)
			if err != nil || frame.Op == wsclient.OpClose {
				return
			}
			op := frame.Op
			if op == wsclient.OpPing {
				op = wsclient.OpPong
			}
			_, _ = conn.Write(wsclient.AppendFrame(nil, op, frame.Data, false))
		}
	}
}

func readOne(t *testing.T, conn *wsclient.Conn) wsclient.Frame {
	t.Helper()
	frame, err := conn.Read()
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

func TestEveryFrameSizeArrivesMaskedAndWholeOverPlainAndSecureConnections(t *testing.T) {
	for _, secure := range []bool{false, true} {
		masked := make(chan bool, 16)
		conn := dial(t, server(t, secure, "", echo(masked)), "/socket?stage=live")
		for _, size := range []int{10, 300, 70000} {
			sent := bytes.Repeat([]byte("a"), size)
			if err := conn.WriteText(sent); err != nil {
				t.Fatal(err)
			}
			got := readOne(t, conn)
			if got.Op != wsclient.OpText || !bytes.Equal(got.Data, sent) || !<-masked {
				t.Fatalf("secure %v size %d came back as op %d with %d bytes", secure, size, got.Op, len(got.Data))
			}
		}
	}
}

func TestAPingIsAnsweredWithAPong(t *testing.T) {
	masked := make(chan bool, 4)
	conn := dial(t, server(t, false, "", echo(masked)), "")
	if err := conn.Ping([]byte("are you there")); err != nil {
		t.Fatal(err)
	}
	if got := readOne(t, conn); got.Op != wsclient.OpPong || string(got.Data) != "are you there" {
		t.Fatalf("the ping was answered with op %d %q", got.Op, got.Data)
	}
}

func TestAServerPingIsAnsweredWithAPongBeforeTheNextFrameIsRead(t *testing.T) {
	ponged := make(chan wsclient.Frame, 1)
	conn := dial(t, server(t, false, "", func(_ *testing.T, conn net.Conn, r *bufio.Reader) {
		_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpPing, []byte("hb"), false))
		frame, _ := wsclient.ReadFrame(r)
		ponged <- frame
		_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpBinary, []byte{1, 2}, false))
	}), "")
	if got := readOne(t, conn); got.Op != wsclient.OpBinary {
		t.Fatalf("read op %d", got.Op)
	}
	if pong := <-ponged; pong.Op != wsclient.OpPong || string(pong.Data) != "hb" {
		t.Fatalf("the server got op %d %q", pong.Op, pong.Data)
	}
}

func closing(payload []byte) session {
	return func(_ *testing.T, conn net.Conn, r *bufio.Reader) {
		_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpClose, payload, false))
		_, _ = wsclient.ReadFrame(r)
	}
}

func closeCodeOf(t *testing.T, conn *wsclient.Conn) *wsclient.CloseError {
	t.Helper()
	_, err := conn.Read()
	var closed *wsclient.CloseError
	if !errors.As(err, &closed) {
		t.Fatalf("the read gave %v, want a close", err)
	}
	return closed
}

func TestACloseFrameIsReadAsAnErrorCarryingItsCode(t *testing.T) {
	conn := dial(t, server(t, false, "", closing(append(binary.BigEndian.AppendUint16(nil, 1001), "going"...))), "")
	if closed := closeCodeOf(t, conn); closed.Code != 1001 || closed.Reason != "going" ||
		!strings.Contains(closed.Error(), "1001") {
		t.Fatalf("closed %+v", closed)
	}
}

func TestACloseFrameWithNoCodeReadsAsNoStatus(t *testing.T) {
	conn := dial(t, server(t, false, "", closing(nil)), "")
	if closed := closeCodeOf(t, conn); closed.Code != wsclient.CodeNoStatus {
		t.Fatalf("closed %+v", closed)
	}
}

func TestAConnectionGoneWithoutACloseFrameReadsAsAnAbnormalClose(t *testing.T) {
	conn := dial(t, server(t, false, "", func(*testing.T, net.Conn, *bufio.Reader) {}), "")
	if closed := closeCodeOf(t, conn); closed.Code != wsclient.CodeAbnormal {
		t.Fatalf("closed %+v", closed)
	}
}

func TestAFrameOverTheReadCapIsRefused(t *testing.T) {
	conn := dial(t, server(t, false, "", func(_ *testing.T, conn net.Conn, _ *bufio.Reader) {
		_, _ = conn.Write(binary.BigEndian.AppendUint64([]byte{0x82, 127}, wsclient.MaxRead+1))
	}), "")
	if _, err := conn.Read(); !errors.Is(err, wsclient.ErrTooLarge) {
		t.Fatalf("the read gave %v", err)
	}
}

func TestAnUpgradeAnsweredWithAnotherStatusFailsTheDial(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(s.Close)
	_, err := wsclient.Dial(t.Context(), "ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if !errors.Is(err, wsclient.ErrHandshake) || !strings.Contains(err.Error(), "403") {
		t.Fatalf("the dial gave %v", err)
	}
}

func TestAWrongAcceptFailsTheDial(t *testing.T) {
	s := server(t, false, "bm90IHRoZSBhbnN3ZXI=", func(*testing.T, net.Conn, *bufio.Reader) {})
	_, err := wsclient.Dial(t.Context(), "ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if !errors.Is(err, wsclient.ErrHandshake) || !strings.Contains(err.Error(), "Accept") {
		t.Fatalf("the dial gave %v", err)
	}
}

func TestAnAddressThatIsNoWebSocketAddressIsRefused(t *testing.T) {
	for _, address := range []string{"https://example.test/", "ws://bad host/", "::"} {
		if _, err := wsclient.Dial(t.Context(), address, nil); err == nil {
			t.Fatalf("%q was dialled", address)
		}
	}
}

func TestADialThatCannotConnectNamesTheHost(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	for _, scheme := range []string{"ws", "wss"} {
		_, err := wsclient.Dial(t.Context(), scheme+"://"+address+"/", nil)
		if err == nil || !strings.Contains(err.Error(), address) {
			t.Fatalf("%s gave %v", scheme, err)
		}
	}
}

func TestAnAddressWithNoPortDialsTheSchemesPort(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for scheme, port := range map[string]string{"ws": ":80", "wss": ":443"} {
		_, err := wsclient.Dial(ctx, scheme+"://127.0.0.1/", nil)
		if err == nil || !strings.Contains(err.Error(), "127.0.0.1"+port) {
			t.Fatalf("%s gave %v", scheme, err)
		}
	}
}

func TestASecureDialChecksTheServersCertificate(t *testing.T) {
	s := server(t, true, "", func(*testing.T, net.Conn, *bufio.Reader) {})
	_, err := wsclient.Dialer{TLS: &tls.Config{MinVersion: tls.VersionTLS12}}.Dial(t.Context(),
		"wss"+strings.TrimPrefix(s.URL, "https"), nil)
	if err == nil {
		t.Fatal("a certificate no root signed was accepted")
	}
}

// brokenConn fails every write and ends every read, as a connection gone in the middle of a handshake.
type brokenConn struct{ net.Conn }

func (brokenConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (brokenConn) Read([]byte) (int, error)  { return 0, io.EOF }

func TestAHandshakeOnAConnectionThatFailsNamesTheStep(t *testing.T) {
	target := &url.URL{Scheme: "ws", Host: "example.test"}
	if _, err := wsclient.Handshake(brokenConn{}, target, nil); err == nil ||
		!strings.Contains(err.Error(), "sending the upgrade") {
		t.Fatalf("the handshake gave %v", err)
	}
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	go func() {
		_, _ = http.ReadRequest(bufio.NewReader(server))
		_ = server.Close()
	}()
	if _, err := wsclient.Handshake(client, target, nil); err == nil ||
		!strings.Contains(err.Error(), "reading the upgrade answer") {
		t.Fatalf("the handshake gave %v", err)
	}
}

func TestAFrameCutShortIsAnError(t *testing.T) {
	whole := wsclient.AppendFrame(nil, wsclient.OpText, bytes.Repeat([]byte("b"), 70000), true)
	for _, cut := range []int{0, 1, 3, 9, 13, 100} {
		if _, err := wsclient.ReadFrame(bytes.NewReader(whole[:cut])); err == nil {
			t.Fatalf("a frame cut at %d bytes was read", cut)
		}
	}
	medium := wsclient.AppendFrame(nil, wsclient.OpText, bytes.Repeat([]byte("c"), 300), false)
	if _, err := wsclient.ReadFrame(bytes.NewReader(medium[:3])); err == nil {
		t.Fatal("a frame cut inside its 16 bit length was read")
	}
}

func TestAWriteOnAClosedConnectionFailsNamingTheSize(t *testing.T) {
	masked := make(chan bool, 4)
	conn := dial(t, server(t, false, "", echo(masked)), "")
	_ = conn.Close()
	if err := conn.WriteText([]byte("late")); err == nil || !strings.Contains(err.Error(), "4 byte") {
		t.Fatalf("the write gave %v", err)
	}
	if _, err := conn.Read(); err == nil {
		t.Fatal("a read on a closed connection gave a frame")
	}
}
