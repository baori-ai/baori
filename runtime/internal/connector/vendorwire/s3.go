package vendorwire

import (
	"errors"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The ways an S3 connection addresses its one bucket: as the first label of its host, or as the first path segment.
const (
	AddressingVirtual = "virtual"
	AddressingPath    = "path"
)

// ErrObjectKey marks an object key or bucket that would leave the connection's one bucket.
var ErrObjectKey = errors.New("the object key could leave the connection's bucket, so nothing was sent")

// maxKeyBytes is the longest object key S3 takes, in UTF-8 bytes.
const maxKeyBytes = 1024

// Bucketed checks a call to S3 stays in the connection's one bucket and writes its path as S3 takes it, encoded
// once per segment: the bucket in the path must be the connection's, the key must not climb, start at the root, hold
// a backslash, a control character or an encoded dot, slash or backslash, or name another bucket, and a virtual
// host must begin with the bucket. The bucket then leaves the path of a virtual-hosted call.
func Bucketed(address *url.URL, bucket, addressing string) error {
	segments := strings.Split(address.EscapedPath(), "/")
	named, err := url.PathUnescape(segments[min(1, len(segments)-1)])
	if bucket == "" || len(segments) < 2 || err != nil || named != bucket {
		return ErrObjectKey
	}
	path, err := prefixOf(address, bucket, addressing)
	if err != nil {
		return err
	}
	if len(segments) > 2 {
		key, err := keyOf(segments[2:])
		if err != nil {
			return err
		}
		path += "/" + key
	}
	if path == "" {
		path = "/"
	}
	address.Path, address.RawPath = path, sigv4.EncodePath(path)
	return nil
}

// prefixOf is what a call's path starts with: the bucket for path-style, nothing for a virtual host that begins with
// the bucket.
func prefixOf(address *url.URL, bucket, addressing string) (string, error) {
	switch addressing {
	case AddressingVirtual:
		if !strings.HasPrefix(address.Hostname(), bucket+".") {
			return "", ErrObjectKey
		}
		return "", nil
	case AddressingPath:
		return "/" + bucket, nil
	}
	return "", errors.New("the connection names no addressing, virtual or path. Run baori build again")
}

func keyOf(segments []string) (string, error) {
	decoded := make([]string, len(segments))
	for at, segment := range segments {
		plain, err := url.PathUnescape(segment)
		if err != nil {
			return "", ErrObjectKey
		}
		decoded[at] = plain
	}
	key := strings.Join(decoded, "/")
	if !plainKey(key) || climbs(key) {
		return "", ErrObjectKey
	}
	return key, nil
}

// plainKey says a key is within S3's length, starts below the root, and holds no backslash, empty segment, control
// character, encoded dot, slash or backslash, or another bucket's address.
func plainKey(key string) bool {
	lower := strings.ToLower(key)
	for _, refused := range []string{`\`, "//", "%2e", "%2f", "%5c"} {
		if strings.Contains(lower, refused) {
			return false
		}
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return key != "" && len(key) <= maxKeyBytes && !strings.HasPrefix(key, "/") &&
		!strings.HasPrefix(lower, "s3:") && !strings.HasPrefix(lower, "arn:")
}

func climbs(key string) bool {
	for segment := range strings.SplitSeq(key, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}
