package sandbox_test

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	probe "github.com/baori-ai/baori/runtime/internal/drivers/aws/sandbox"
	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// gateway is a fake API Gateway WebSocket stage: it closes a connection idle for idle with idleCode, any connection
// at maxAge with ageCode, and one that sent a data frame over frameLimit bytes with 1009. Zero turns a limit off.
// greet sends a text frame first; silent leaves pings unanswered.
type gateway struct {
	idle, maxAge      time.Duration
	idleCode, ageCode int
	frameLimit        int
	greet, silent     bool
}

const (
	codeIdle    = 1001
	codeAge     = 1000
	codeTooBig  = 1009
	apiGWFrame  = 32 << 10
	searchLow   = 1 << 10
	searchHigh  = 256 << 10
	searchStep  = 256
	probeSettle = 5 * time.Second
)

// dial gives a Dial that upgrades a net.Pipe served by the fake, so the probes run on synctest's fake clock.
func (g gateway) dial(t *testing.T) probe.Dial {
	t.Helper()
	return func(context.Context) (*wsclient.Conn, error) {
		client, server := net.Pipe()
		go g.serve(server)
		return wsclient.Handshake(client, &url.URL{Scheme: "wss", Host: "api.test", Path: "/live"}, nil)
	}
}

func (g gateway) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	request, err := http.ReadRequest(reader)
	if err != nil {
		return
	}
	_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Accept: "+wsclient.Accept(request.Header.Get("Sec-WebSocket-Key"))+"\r\n\r\n")
	if g.greet {
		_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpText, []byte(`{"hello":true}`), false))
	}
	g.listen(conn, reader)
}

// listen reads frames until a limit fires, answering pings unless silent.
func (g gateway) listen(conn net.Conn, reader *bufio.Reader) {
	opened, heard := time.Now(), time.Now()
	for {
		code, at := g.next(opened, heard)
		_ = conn.SetReadDeadline(at)
		frame, err := wsclient.ReadFrame(reader)
		var timeout net.Error
		switch {
		case errors.As(err, &timeout) && timeout.Timeout():
			g.close(conn, reader, code)
			return
		case err != nil || frame.Op == wsclient.OpClose:
			return
		case g.frameLimit > 0 && len(frame.Data) > g.frameLimit:
			g.close(conn, reader, codeTooBig)
			return
		case frame.Op == wsclient.OpPing && !g.silent:
			_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpPong, frame.Data, false))
		}
		heard = time.Now()
	}
}

// next is the limit that fires first: its close code and when.
func (g gateway) next(opened, heard time.Time) (int, time.Time) {
	code, at := 0, time.Time{}
	if g.idle > 0 {
		code, at = g.idleCode, heard.Add(g.idle)
	}
	if g.maxAge > 0 && (at.IsZero() || opened.Add(g.maxAge).Before(at)) {
		code, at = g.ageCode, opened.Add(g.maxAge)
	}
	return code, at
}

// close sends the close frame while it drains what the client still sends, as the pipe does not buffer.
func (g gateway) close(conn net.Conn, reader *bufio.Reader, code int) {
	_ = conn.SetReadDeadline(time.Time{})
	go func() {
		_, _ = conn.Write(wsclient.AppendFrame(nil, wsclient.OpClose, binary.BigEndian.AppendUint16(nil,
			uint16(code)), false)) //nolint:gosec // a close code fits 16 bits
		_ = conn.Close()
	}()
	for {
		if _, err := wsclient.ReadFrame(reader); err != nil {
			return
		}
	}
}

func TestAnIdleConnectionIsTimedToTheServersClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := gateway{idle: broadcast.Idle, idleCode: codeIdle, greet: true}
		got, err := probe.IdleTime(t.Context(), fake.dial(t), broadcast.Idle+5*time.Minute)
		if err != nil || got != (probe.Closed{After: broadcast.Idle, Code: codeIdle}) {
			t.Fatalf("got %v %v", got, err)
		}
	})
}

func TestAnIdleConnectionTheServerKeepsIsReportedOpenAtTheCeiling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got, err := probe.IdleTime(t.Context(), gateway{}.dial(t), 300*time.Millisecond)
		if err != nil || got != (probe.Closed{After: 300 * time.Millisecond, Open: true}) {
			t.Fatalf("got %v %v", got, err)
		}
		if !strings.Contains(got.String(), "still open at 300ms") {
			t.Fatalf("it reads %q", got)
		}
	})
}

func TestAConnectionDroppedWithoutACloseFrameReadsAsAbnormal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dial := func(context.Context) (*wsclient.Conn, error) {
			client, server := net.Pipe()
			go func() {
				reader := bufio.NewReader(server)
				request, _ := http.ReadRequest(reader)
				_, _ = io.WriteString(server, "HTTP/1.1 101 Switching Protocols\r\nSec-WebSocket-Accept: "+
					wsclient.Accept(request.Header.Get("Sec-WebSocket-Key"))+"\r\n\r\n")
				<-time.After(time.Minute)
				_ = server.Close()
			}()
			return wsclient.Handshake(client, &url.URL{Scheme: "ws", Host: "api.test"}, nil)
		}
		got, err := probe.IdleTime(t.Context(), dial, time.Hour)
		if err != nil || got != (probe.Closed{After: time.Minute, Code: wsclient.CodeAbnormal}) {
			t.Fatalf("got %v %v", got, err)
		}
		if !strings.Contains(got.String(), "closed after 1m0s with code 1006") {
			t.Fatalf("it reads %q", got)
		}
	})
}

func TestTheKeepaliveHoldsAConnectionPastTheIdleLimitToItsMaximumAge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := gateway{idle: broadcast.Idle, idleCode: codeIdle, maxAge: broadcast.MaxAge, ageCode: codeAge}
		got, err := probe.Lifetime(t.Context(), fake.dial(t), broadcast.Heartbeat, broadcast.MaxAge+10*time.Minute)
		if err != nil || got != (probe.Closed{After: broadcast.MaxAge, Code: codeAge}) {
			t.Fatalf("got %v %v", got, err)
		}
	})
}

func TestTheLargestFrameIsFoundToWithinTheStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := gateway{frameLimit: apiGWFrame}
		got, err := probe.LargestFrame(t.Context(), fake.dial(t), searchLow, searchHigh, searchStep, probeSettle)
		if err != nil || got.Accepted > apiGWFrame || got.Accepted <= apiGWFrame-searchStep ||
			got.Refused <= apiGWFrame || got.Refused-got.Accepted > searchStep || got.Code != codeTooBig {
			t.Fatalf("got %+v %v", got, err)
		}
		if !strings.Contains(got.String(), "refused with code 1009") {
			t.Fatalf("it reads %q", got)
		}
	})
}

func TestAServerThatTakesEveryFrameIsReportedAsSuch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got, err := probe.LargestFrame(t.Context(), gateway{}.dial(t), searchLow, searchHigh, searchStep, probeSettle)
		if err != nil || got != (probe.Frames{Accepted: searchHigh}) {
			t.Fatalf("got %+v %v", got, err)
		}
		if got.String() != "every frame up to 262144 bytes accepted" {
			t.Fatalf("it reads %q", got)
		}
	})
}

func TestAFrameLeftUnansweredWithinTheSettleTimeCountsAsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := gateway{frameLimit: apiGWFrame, silent: true}
		got, err := probe.LargestFrame(t.Context(), fake.dial(t), searchLow, searchHigh, searchStep, probeSettle)
		if err != nil || got.Accepted > apiGWFrame || got.Refused <= apiGWFrame || got.Code != codeTooBig {
			t.Fatalf("got %+v %v", got, err)
		}
	})
}

func TestASearchWhoseLowFrameIsRefusedSaysSo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := gateway{frameLimit: 100}
		_, err := probe.LargestFrame(t.Context(), fake.dial(t), searchLow, searchHigh, searchStep, probeSettle)
		if err == nil || !strings.Contains(err.Error(), "even a 1024 byte frame was refused with code 1009") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestASearchThatIsNoSearchIsRefused(t *testing.T) {
	for _, bounds := range [][3]int{
		{10, searchHigh, searchStep}, {searchLow, searchLow, searchStep}, {searchLow, searchHigh, 0},
	} {
		_, err := probe.LargestFrame(t.Context(), gateway{}.dial(t), bounds[0], bounds[1], bounds[2], probeSettle)
		if err == nil || !strings.Contains(err.Error(), "do not make a search") {
			t.Fatalf("%v gave %v", bounds, err)
		}
	}
}

// failing is a Dial that fails from the given attempt on.
func failing(t *testing.T, from int) probe.Dial {
	t.Helper()
	attempt, open := 0, gateway{frameLimit: apiGWFrame}.dial(t)
	return func(ctx context.Context) (*wsclient.Conn, error) {
		attempt++
		if attempt >= from {
			return nil, errors.New("the stage is gone")
		}
		return open(ctx)
	}
}

func TestEveryProbeNamesAFailedDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if _, err := probe.IdleTime(t.Context(), failing(t, 1), time.Minute); err == nil ||
			!strings.Contains(err.Error(), "A4 idle: the stage is gone") {
			t.Fatalf("idle gave %v", err)
		}
		if _, err := probe.Lifetime(t.Context(), failing(t, 1), time.Minute, time.Hour); err == nil ||
			!strings.Contains(err.Error(), "A4 lifetime: the stage is gone") {
			t.Fatalf("lifetime gave %v", err)
		}
		for from := 1; from <= 3; from++ {
			_, err := probe.LargestFrame(t.Context(), failing(t, from), searchLow, searchHigh, searchStep, probeSettle)
			if err == nil || !strings.Contains(err.Error(), "A4 frames: dialling for a") {
				t.Fatalf("a dial failing from attempt %d gave %v", from, err)
			}
		}
	})
}

func TestAProbeOnAConnectionAlreadyClosedFailsOrCountsAsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dial := func(ctx context.Context) (*wsclient.Conn, error) {
			conn, err := gateway{}.dial(t)(ctx)
			if err == nil {
				_ = conn.Close()
			}
			return conn, err
		}
		if _, err := probe.IdleTime(t.Context(), dial, time.Minute); err == nil {
			t.Fatal("an idle watch on a closed connection gave no error")
		}
		if _, err := probe.LargestFrame(t.Context(), dial, searchLow, searchHigh, searchStep, probeSettle); err == nil ||
			!strings.Contains(err.Error(), "code 1006") {
			t.Fatalf("a probe on a closed connection gave %v", err)
		}
	})
}

// testsOf names the Test functions the sandbox package builds under the tags, with the file of each.
func testsOf(t *testing.T, tags ...string) map[string]string {
	t.Helper()
	context := build.Default
	context.BuildTags = tags
	pkg, err := context.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, name := range append(pkg.TestGoFiles, pkg.XTestGoFiles...) {
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "TestSandbox") {
				found[fn.Name.Name] = name
			}
		}
	}
	return found
}

func TestTheA4SandboxTestBuildsUnderTheSandboxTagAloneAndNotFromTheOpenFile(t *testing.T) {
	if file, ok := testsOf(t, "awssandbox")["TestSandboxWebSocketLimits"]; !ok || file == "open_test.go" {
		t.Fatalf("under awssandbox alone the A4 test is in %q (%v)", file, ok)
	}
	if file := testsOf(t, "awssandbox", "awssandboxopen")["TestSandboxWebSocketLimits"]; file == "open_test.go" {
		t.Fatal("the A4 test is still in open_test.go")
	}
}
