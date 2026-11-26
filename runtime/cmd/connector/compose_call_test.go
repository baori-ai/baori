//go:build dockerproofs

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// call sends one request to the stand-in and reads its JSON answer. A read or a mode switch that met a transport
// error, never an answer, is tried once more, since sending it twice gives the same result; issuing a code is not.
func (p *proof) call(method, url string, body, into any) error {
	answer, err := p.send(method, url, body)
	if err != nil && (method == http.MethodGet || strings.HasSuffix(url, "/stand-in/mode")) {
		answer, err = p.send(method, url, body)
	}
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if answer.StatusCode >= 300 {
		return fmt.Errorf("%s %s answered %d: %s", method, url, answer.StatusCode, raw)
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(raw, into)
}

func (p *proof) send(method, url string, body any) (*http.Response, error) {
	data, _ := json.Marshal(body)
	request, _ := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(data))
	request.Header.Set("Content-Type", "application/json")
	return p.client.Do(request)
}

// until polls the stand-in's status with a bounded deadline until the condition holds; no fixed sleep is used.
func (p *proof) until(holds func(map[string]any) bool) (map[string]any, error) {
	deadline := time.Now().Add(waitWithin)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var status map[string]any
	for time.Now().Before(deadline) {
		if p.call(http.MethodGet, standInURL+"/stand-in/status", nil, &status) == nil && holds(status) {
			return status, nil
		}
		<-tick.C
	}
	return status, fmt.Errorf("the stand-in never reached the condition: %v", status)
}

// observed waits for an observed state the connector reported that satisfies the condition.
func (p *proof) observed(t *testing.T, holds func(egret.ObservedState) bool) egret.ObservedState {
	t.Helper()
	var state egret.ObservedState
	_, err := p.until(func(s map[string]any) bool {
		raw, _ := json.Marshal(s["observed"])
		return json.Unmarshal(raw, &state) == nil && holds(state)
	})
	if err != nil {
		t.Fatalf("no observed state held: %v (last %+v)", err, state)
	}
	return state
}

// mode sets the reply the stand-in serves: its Egret statement and key rotation only.
func (p *proof) mode(t *testing.T, mode string) {
	t.Helper()
	if err := p.call(http.MethodPost, standInURL+"/stand-in/mode", map[string]string{"mode": mode}, nil); err != nil {
		t.Fatalf("setting the stand-in to %s: %v", mode, err)
	}
}

func selfSigned() ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "stand-in-egret"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		DNSNames: []string{"stand-in-egret", "localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	keyDER, _ := x509.MarshalPKCS8PrivateKey(key)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}
