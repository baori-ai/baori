package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// enrolPath is where Egret takes the production enrol request.
const enrolPath = "/connector/enrol"

// enrolAnswer is what Egret answers a refused enrol request with: a reason code alone.
type enrolAnswer struct {
	Code string `json:"code"`
}

// enroller sends the production enrol request: the single-use code from the secret store, the server public key and
// the environment, over HTTPS to Egret. A refusal stops enrolment with the named reason Egret gave, such as
// enrol-code-expired or enrol-code-used, and the code itself is never printed.
func enroller(address, environment string) func(context.Context, *http.Client, egret.EnrolRequest) error {
	return func(ctx context.Context, client *http.Client, request egret.EnrolRequest) error {
		if !strings.HasPrefix(address, "https://") {
			return egret.ErrRefused
		}
		request.Environment = environment
		body, err := json.Marshal(request)
		if err != nil {
			return err
		}
		call, err := http.NewRequestWithContext(ctx, http.MethodPost, address+enrolPath, bytes.NewReader(body))
		if err != nil {
			return err
		}
		call.Header.Set("Content-Type", "application/json")
		if client == nil {
			client = http.DefaultClient
		}
		answer, err := client.Do(call)
		if err != nil {
			return err
		}
		defer func() { _ = answer.Body.Close() }()
		if answer.StatusCode < 300 {
			return nil
		}
		var refused enrolAnswer
		_ = json.NewDecoder(io.LimitReader(answer.Body, egret.MaxBody)).Decode(&refused)
		return reasonOf(refused.Code)
	}
}

// reasonOf maps Egret's reason code to the named refusal, or a plain refusal for a code the connector does not name.
func reasonOf(code string) error {
	for _, named := range []egret.Refusal{
		egret.ErrCodeExpired, egret.ErrCodeUsed, egret.ErrCodeRateLimited, egret.ErrFingerprintMismatch,
	} {
		if code == named.Code {
			return named
		}
	}
	return egret.Refusal{Code: "enrol-refused"}
}
