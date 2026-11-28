package egressproxy

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TrustFile is where, under the build's scratch, the CA certificate is put for npm and pip to trust.
const TrustFile = ".ca/build-ca.pem"

// How often and how many times WaitCA reads the proxy's log for its CA certificate: ten seconds in all.
const (
	caPoll  = 100 * time.Millisecond
	caTries = 100
)

// ErrNoCA is returned when the proxy published no CA certificate in time.
var ErrNoCA = errors.New("the build's proxy published no CA certificate")

// WaitCA reads the proxy's log with logs until it holds the CA certificate, and gives it in PEM.
func WaitCA(ctx context.Context, logs func(context.Context) ([]byte, error)) ([]byte, error) {
	ticker := time.NewTicker(caPoll)
	defer ticker.Stop()
	for range caTries {
		read, err := logs(ctx)
		if err != nil {
			return nil, fmt.Errorf("reading the proxy's log: %w", err)
		}
		if cert := CAFromLog(read); cert != nil {
			return cert, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
	return nil, ErrNoCA
}

// TrustArchive is the tar of TrustFile holding the CA certificate alone, readable by everyone and owned by uid. It
// is written to memory with fixed headers, which cannot fail.
func TrustArchive(certPEM []byte, uid int) []byte {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	at := time.Unix(0, 0)
	dir, _, _ := strings.Cut(TrustFile, "/")
	_ = tw.WriteHeader(&tar.Header{
		Name: dir + "/", Typeflag: tar.TypeDir, Mode: 0o555, Uid: uid, Gid: uid, ModTime: at,
	})
	_ = tw.WriteHeader(&tar.Header{
		Name: TrustFile, Typeflag: tar.TypeReg, Mode: 0o444, Size: int64(len(certPEM)), Uid: uid, Gid: uid,
		ModTime: at,
	})
	_, _ = tw.Write(certPEM)
	_ = tw.Close()
	return out.Bytes()
}
