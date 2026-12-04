package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	tracesPath = "/v1/traces"
	retries    = 4
	firstWait  = time.Second
	mostWait   = 30 * time.Second
	sendLimit  = 10 * time.Second
	mostAnswer = 1 << 16
)

// Collector is where traces go: the otlp connection's name, its base address, the headers read through env() and
// the connection's fenced network, which reaches only the declared host and port.
type Collector struct {
	Connection string
	URL        string
	Headers    map[string]string
	Network    http.RoundTripper
}

// sent is how one send ended: its status, whether it may be tried again and after how long, spans the collector
// refused in a 200 answer, and whether the collector could not be reached at all (no answer came back).
type sent struct {
	status      int
	retry       bool
	wait        time.Duration
	rejected    int
	unreachable bool
}

type partial struct {
	PartialSuccess *struct {
		RejectedSpans json.Number `json:"rejectedSpans"`
	} `json:"partialSuccess"`
}

func (c Collector) send(ctx context.Context, body []byte) sent {
	bounded, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	address := strings.TrimSuffix(c.URL, "/") + tracesPath
	request, err := http.NewRequestWithContext(bounded, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return sent{}
	}
	for name, value := range c.Headers {
		request.Header.Set(name, value)
	}
	request.Header.Set("content-type", "application/json")
	response, err := (&http.Client{Transport: c.Network, CheckRedirect: refuseRedirect}).Do(request)
	if err != nil && response != nil {
		return sent{status: response.StatusCode}
	}
	if err != nil {
		return sent{retry: ctx.Err() == nil, unreachable: true}
	}
	defer func() { _ = response.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(response.Body, mostAnswer))
	switch {
	case response.StatusCode == http.StatusOK:
		return sent{status: http.StatusOK, rejected: rejectedIn(answer)}
	case retryable(response.StatusCode):
		return sent{status: response.StatusCode, retry: true, wait: retryAfter(response.Header)}
	}
	return sent{status: response.StatusCode}
}

func refuseRedirect(*http.Request, []*http.Request) error {
	return fmt.Errorf("a trace collector may not redirect")
}

func retryable(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

func rejectedIn(answer []byte) int {
	var read partial
	if json.Unmarshal(answer, &read) != nil || read.PartialSuccess == nil {
		return 0
	}
	count, _ := strconv.Atoi(read.PartialSuccess.RejectedSpans.String())
	return count
}

func retryAfter(header http.Header) time.Duration {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err != nil || seconds < 0 {
		return 0
	}
	return min(time.Duration(seconds)*time.Second, mostWait)
}
