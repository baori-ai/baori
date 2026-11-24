package sigv4

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
)

// HeaderChecksumSHA256 carries the base64 SHA-256 of a body, which S3 checks before it stores the object.
const HeaderChecksumSHA256 = "x-amz-checksum-sha256"

// SignHTTP signs a request in place with the Authorization header: it writes the query as it is signed, hashes the
// body into x-amz-content-sha256, adds x-amz-checksum-sha256 for a body unless the scope leaves it out, and covers
// the host, content-type, content-md5 and every x-amz header. S3 refuses a request that carries an unsigned
// content-md5, and no header the transport or a proxy may rewrite is signed. It gives the signature, so a caller can
// take it out of anything it shows.
func SignHTTP(request *http.Request, scope Scope) (string, error) {
	body, err := bodyOf(request)
	if err != nil {
		return "", err
	}
	hash := Hash(body)
	request.Header.Set(HeaderContentSHA256, hash)
	if len(body) > 0 && !scope.NoChecksum {
		sum := sha256.Sum256(body)
		request.Header.Set(HeaderChecksumSHA256, base64.StdEncoding.EncodeToString(sum[:]))
	}
	request.Header.Set(HeaderDate, scope.Time.UTC().Format(TimeFormat))
	request.URL.RawQuery = CanonicalQuery(request.URL.Query())
	host := request.Host
	if host == "" {
		host = request.URL.Host
	}
	headers := map[string]string{"host": host}
	for name, values := range request.Header {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "x-amz-") || lower == "content-type" || lower == "content-md5" {
			headers[lower] = strings.Join(values, ",")
		}
	}
	signed := Sign(scope, Request{
		Method: request.Method, Path: request.URL.EscapedPath(), Query: request.URL.RawQuery, Headers: headers,
		PayloadHash: hash,
	})
	request.Header.Set("Authorization", Authorization(scope, signed))
	return signed.Signature, nil
}

func bodyOf(request *http.Request) ([]byte, error) {
	if request.GetBody == nil {
		return nil, nil
	}
	reader, err := request.GetBody()
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	return io.ReadAll(reader)
}
