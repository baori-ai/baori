package vendortest

import (
	"io"
	"testing"
)

func TestAnAnswerWrittenAndClosedWhileTheReaderFoundNothingIsStillRead(t *testing.T) {
	client, server := connected(nil)
	client.in.empty = func() {
		client.in.empty = nil
		_, _ = server.Write([]byte("answer"))
		_ = server.Close()
	}
	got, err := io.ReadAll(client)
	if err != nil || string(got) != "answer" {
		t.Fatalf("the reader got %q and %v, not the answer written before the close", got, err)
	}
}
