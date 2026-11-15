package mail

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

func scripted(t *testing.T, answer string, limit int64) *wire {
	t.Helper()
	client, server := net.Pipe()
	go func() { _, _ = io.Copy(io.Discard, server) }()
	go func() {
		_, _ = io.WriteString(server, answer)
		_ = server.Close()
	}()
	t.Cleanup(func() { _ = client.Close() })
	return newWire(client, limit)
}

func TestTheIMAPReaderRefusesABadGreetingALongLineAndABrokenLiteral(t *testing.T) {
	if err := scripted(t, "* BYE not today\r\n", 1024).greeting(); !errors.Is(err, errProtocol) {
		t.Fatalf("a greeting that is not OK is refused, got %v", err)
	}
	if _, err := scripted(t, strings.Repeat("a", longestLine+10), 1<<20).response(); !errors.Is(err, errProtocol) {
		t.Fatalf("a line longer than the longest is refused, got %v", err)
	}
	if _, err := scripted(t, "* 1 FETCH (BODY[] {40}\r\nshort", 1024).response(); !errors.Is(err, errProtocol) {
		t.Fatalf("a literal that breaks off is refused, got %v", err)
	}
	if _, err := scripted(t, "* 1 FETCH (BODY[] {9999999999999999999}\r\n", 1024).response(); err == nil {
		t.Fatal("a literal size that cannot be read is refused")
	}
	_, err := scripted(t, "* 1 FETCH (BODY[] {600}\r\n", 512).response()
	if !errors.Is(err, connections.ErrTooLarge) {
		t.Fatalf("a literal over the limit is refused before it is read, got %v", err)
	}
}

func TestACommandAnsweredWithoutOKOrCutOffIsRefused(t *testing.T) {
	w := scripted(t, "b1 NO not allowed\r\n", 1024)
	if _, err := w.command("EXAMINE \"INBOX\""); err == nil || !strings.Contains(err.Error(), "EXAMINE answered NO") {
		t.Fatalf("a NO is refused with the command named, got %v", err)
	}
	if _, err := scripted(t, "* 1 EXISTS\r\n", 1024).command("NOOP"); !errors.Is(err, errProtocol) {
		t.Fatalf("an answer that ends before its tag is refused, got %v", err)
	}
	closed, server := net.Pipe()
	_ = server.Close()
	if _, err := newWire(closed, 1).command("NOOP"); !errors.Is(err, errProtocol) {
		t.Fatalf("a command that cannot be sent is refused, got %v", err)
	}
}

func TestFetchedKeepsOnlyFetchResponsesThatNameAUIDAndCarryALiteral(t *testing.T) {
	got := fetched([]response{
		{text: "* 1 FETCH (UID 4 BODY[] {2}", literals: [][]byte{[]byte("hi")}},
		{text: "* 2 FETCH (FLAGS (\\Seen))"},
		{text: "* 3 EXISTS", literals: [][]byte{[]byte("no")}},
		{text: "* 4 FETCH (UID", literals: [][]byte{[]byte("no")}},
	})
	if len(got) != 1 || string(got["4"]) != "hi" {
		t.Fatalf("only the one whole fetch is kept, got %v", got)
	}
	if found, err := fetch(nil, nil); err != nil || len(found) != 0 {
		t.Fatalf("fetching nothing sends nothing, got %v and %v", found, err)
	}
	if summary("5", []byte("not a message"), 10)["id"] != "5" {
		t.Fatal("an unreadable message still lists its id")
	}
	if limitOf(map[string]any{"limit": float64(500)}) != largestLimit || limitOf(nil) != defaultLimit {
		t.Fatal("the limit is bounded")
	}
}
