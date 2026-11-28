package egressproxy

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

// waitCase is one proxy log WaitCA reads: what each read gives, whether the context ends, and what WaitCA gives.
type waitCase struct {
	name    string
	logs    func(reads int) ([]byte, error)
	cancel  bool
	want    []byte
	wantErr error
}

// TestWaitCAReadsTheProxyLogUntilTheCAIsThere proves the builder waits for the proxy's CA line, gives up with
// ErrNoCA when it never comes, and passes on a log it cannot read and a context that ends, all on synctest's clock.
func TestWaitCAReadsTheProxyLogUntilTheCAIsThere(t *testing.T) {
	ca, err := NewCA("example.com", time.Now())
	if err != nil {
		t.Fatalf("making the CA: %v", err)
	}
	line := CALine(ca.PEM())
	unreadable := errors.New("no such container")
	cases := []waitCase{
		{"published on the third read", func(reads int) ([]byte, error) {
			if reads < 3 {
				return []byte("starting\n"), nil
			}
			return line, nil
		}, false, ca.PEM(), nil},
		{"never published", func(int) ([]byte, error) { return nil, nil }, false, nil, ErrNoCA},
		{"an unreadable log", func(int) ([]byte, error) { return nil, unreadable }, false, nil, unreadable},
		{"a context that ends", func(int) ([]byte, error) { return nil, nil }, true, nil, context.Canceled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { synctest.Test(t, c.check) })
	}
}

func (c waitCase) check(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reads := 0
	got, err := WaitCA(ctx, func(context.Context) ([]byte, error) {
		reads++
		if c.cancel {
			cancel()
		}
		return c.logs(reads)
	})
	if !bytes.Equal(got, c.want) || !errors.Is(err, c.wantErr) {
		t.Fatalf("got %q %v, want %q %v", got, err, c.want, c.wantErr)
	}
}

// @obligation AC-21
// TestTrustArchiveHoldsTheCertificateAlone proves what the builder puts into the build's scratch is the CA
// certificate alone, readable and owned by the build's user, and never a private key.
func TestTrustArchiveHoldsTheCertificateAlone(t *testing.T) {
	ca, err := NewCA("example.com", time.Now())
	if err != nil {
		t.Fatalf("making the CA: %v", err)
	}
	reader := tar.NewReader(bytes.NewReader(TrustArchive(ca.PEM(), 2000)))
	got := map[string]string{}
	for {
		header, err := reader.Next()
		if err != nil {
			break
		}
		body, _ := io.ReadAll(reader)
		if header.Uid != 2000 || header.Mode&0o222 != 0 {
			t.Fatalf("%s is owned by %d with mode %o", header.Name, header.Uid, header.Mode)
		}
		got[header.Name] = string(body)
	}
	want := map[string]string{".ca/": "", TrustFile: string(ca.PEM())}
	if len(got) != len(want) || got[".ca/"] != "" || got[TrustFile] != want[TrustFile] ||
		bytes.Contains([]byte(got[TrustFile]), []byte("PRIVATE")) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestAProxyWithNoLogIsRefused refuses to serve a proxy that has nowhere to publish its CA and refusals.
func TestAProxyWithNoLogIsRefused(t *testing.T) {
	err := Serve(t.Context(), Settings{Address: "127.0.0.1:0", Registry: "registry.npmjs.org:443"})
	if !errors.Is(err, errNoLog) {
		t.Fatalf("a proxy with no log gave %v", err)
	}
}
