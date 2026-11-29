package delivery

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// Sender posts one attempt: https only, through the fence's transport, which reads no proxy from the environment and
// dials only an address it checked, following no redirect and reading at most ResponseCap of the answer.
type Sender struct {
	Fence connections.Fence
	Now   func() time.Time
}

// Attempt is one post: the address name, the url declared under it now, its secret, the previous secret while a
// rotation window is open (empty otherwise), the stable delivery id and the encoded body.
type Attempt struct {
	Address  string
	URL      string
	Secret   string
	Previous string
	ID       string
	Body     []byte
}

// Send posts the attempt, signed afresh with a new timestamp, and gives how it ended. With a previous secret the one
// Baori-Signature header carries both signatures joined by a comma; without one it is the single signature alone.
func (s Sender) Send(ctx context.Context, attempt Attempt) Outcome {
	timed, cancel := context.WithTimeout(ctx, AttemptTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(timed, http.MethodPost, attempt.URL, bytes.NewReader(attempt.Body))
	if err != nil || request.URL.Scheme != "https" || request.URL.User != nil || request.URL.Host == "" {
		return stop(ClassURL)
	}
	stamp := signing.Stamp(s.Now())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "baori-guard")
	request.Header.Set(signing.DeliveryIDHeader, attempt.ID)
	request.Header.Set(signing.DeliveryTimestampHeader, stamp)
	request.Header.Set(signing.DeliverySignatureHeader, signatureOf(attempt, stamp))
	response, err := s.client(attempt.Address).Do(request)
	if err != nil {
		return failure(err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, ResponseCap))
	_ = response.Body.Close()
	return answered(response.StatusCode)
}

// signatureOf signs an attempt under its secret, and under the previous secret too while one is given.
func signatureOf(attempt Attempt, stamp string) string {
	if attempt.Previous == "" {
		return signing.Sign(attempt.Secret, stamp, attempt.Body)
	}
	return signing.SignBoth(attempt.Secret, attempt.Previous, stamp, attempt.Body)
}

func (s Sender) client(address string) *http.Client {
	return &http.Client{
		Transport: s.Fence.Transport("delivery " + address),
		Timeout:   AttemptTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// answered judges a receiver's status: 2xx delivered; 408, 429 and 5xx retry; any 3xx and every other 4xx stop.
func answered(status int) Outcome {
	switch {
	case status >= 200 && status < 300:
		return Outcome{Delivered: true}
	case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		return Outcome{Class: ClassStatus, Status: status, Retry: true}
	}
	return Outcome{Class: ClassStatus, Status: status}
}

// failure judges a send that got no answer: a fence refusal stops; a timeout, TLS or network failure retries.
func failure(err error) Outcome {
	var timeout interface{ Timeout() bool }
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var verify *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	switch {
	case errors.Is(err, connections.ErrFenced):
		return stop(ClassRefused)
	case errors.As(err, &verify) || errors.As(err, &unknown) || errors.As(err, &invalid) ||
		errors.As(err, &hostname) || errors.As(err, &record):
		return retry(ClassTLS)
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		return retry(ClassTimeout)
	}
	return retry(ClassNetwork)
}
