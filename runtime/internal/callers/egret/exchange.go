package egret

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers"
	"github.com/baori-ai/baori/runtime/internal/callers/console"
	baoriegret "github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The headers of the exchange call, the same the connector signs its calls with.
const (
	HeaderSignature = "Baori-Signature"
	HeaderContract  = "Baori-Contract-Version"
)

// The bounds of the exchange: how long it may take and how much of its answer is read.
const (
	exchangeFor   = 10 * time.Second
	exchangeLimit = 1 << 16
)

// ExchangeRequest is the body of the exchange call: the one-time code, the attempt it answers and its secret part,
// the exact redirect address, the environment, and for a step-up the challenge and the action digest Egret signs the
// confirmation for.
type ExchangeRequest struct {
	Code            string `json:"code"`
	Attempt         string `json:"attempt"`
	AttemptSecret   string `json:"attempt_secret"`
	Redirect        string `json:"redirect_uri"`
	Environment     string `json:"environment"`
	Challenge       string `json:"challenge,omitempty"`
	ActionDigest    string `json:"action_digest,omitempty"`
	ContractVersion string `json:"contract_version"`
}

// ExchangeReply is Egret's answer: the identity statement and, for a step-up, the confirmation, each a DSSE envelope
// held as its exact JSON text. A document sent as a JSON string, such as a compact JWS, is held as that string, so its
// verification refuses it with jws-refused.
type ExchangeReply struct {
	Statement    string `json:"-"`
	Confirmation string `json:"-"`
}

// exchangeWire is the reply as it travels, each document as raw JSON.
type exchangeWire struct {
	Statement    json.RawMessage `json:"statement"`
	Confirmation json.RawMessage `json:"confirmation,omitempty"`
}

// MarshalJSON writes each document as the envelope object it holds, or as a string when it holds no JSON object.
func (r ExchangeReply) MarshalJSON() ([]byte, error) {
	return json.Marshal(exchangeWire{Statement: documentWire(r.Statement), Confirmation: documentWire(r.Confirmation)})
}

// UnmarshalJSON reads each document as its exact JSON text, or the text of a JSON string.
func (r *ExchangeReply) UnmarshalJSON(data []byte) error {
	var wire exchangeWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	statement, okStatement := documentText(wire.Statement)
	confirmation, okConfirmation := documentText(wire.Confirmation)
	if !okStatement || !okConfirmation {
		return Refusal{Code: CodeShape}
	}
	*r = ExchangeReply{Statement: statement, Confirmation: confirmation}
	return nil
}

func documentWire(text string) json.RawMessage {
	if text == "" {
		return nil
	}
	trimmed := bytes.TrimSpace([]byte(text))
	if len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
		return json.RawMessage(text)
	}
	quoted, _ := json.Marshal(text)
	return quoted
}

// documentText is a document's text: an object's exact bytes, a string's value, or nothing for null or absent.
func documentText(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	switch {
	case len(trimmed) == 0 || string(trimmed) == "null":
		return "", true
	case trimmed[0] == '{':
		return string(raw), true
	case trimmed[0] == '"':
		var text string
		return text, json.Unmarshal(trimmed, &text) == nil
	default:
		return "", false
	}
}

// Exchange trades a code for the person by calling Egret, signed with the connector key and carrying the attempt's
// secret part, and checks the statement it answers with. A step-up sign-in also holds the confirmation Egret signed
// for its challenge, server side.
func (i *Issuer) Exchange(ctx context.Context, code string, started store.ConsolePending) (callers.Person, error) {
	request := ExchangeRequest{
		Code: code, Attempt: Attempt(started), AttemptSecret: started.Verifier, Redirect: started.Redirect,
		Environment: i.options.Console.Environment, ContractVersion: ContractVersion,
	}
	challenge, stepUp := console.ChallengeOf(started.Nonce)
	if stepUp {
		digest, err := i.digestOf(challenge)
		if err != nil {
			return callers.Person{}, Refusal{Code: CodeExchange}
		}
		request.Challenge, request.ActionDigest = challenge, digest
	}
	reply, err := i.call(ctx, request)
	if err != nil {
		return callers.Person{}, err
	}
	person, err := i.Verify(reply.Statement, started)
	if err != nil {
		return callers.Person{}, err
	}
	if stepUp && (reply.Confirmation == "" || i.options.Holder.Hold(ctx, challenge, reply.Confirmation) != nil) {
		return callers.Person{}, Refusal{Code: CodeExchange}
	}
	return person, nil
}

func (i *Issuer) digestOf(challenge string) (string, error) {
	if i.options.Digest == nil || i.options.Holder == nil {
		return "", Refusal{Code: CodeExchange}
	}
	return i.options.Digest(challenge)
}

// call posts the exchange to Egret's token address, signed with the connector key over the method, path, body hash,
// time and a one-time number, through the fenced network.
func (i *Issuer) call(ctx context.Context, body ExchangeRequest) (ExchangeReply, error) {
	refused := Refusal{Code: CodeExchange}
	address, err := url.Parse(i.options.Console.Token)
	if err != nil || address.Scheme != "https" || i.options.Key == nil {
		return ExchangeReply{}, refused
	}
	data, _ := json.Marshal(body)
	sig, err := baoriegret.SignRequest(i.options.Key, baoriegret.Suite(), http.MethodPost, address.Path, data,
		i.options.Now(), oneTime())
	if err != nil {
		return ExchangeReply{}, refused
	}
	header, _ := json.Marshal(sig)
	read, status, err := i.post(ctx, address.String(), data, string(header))
	var reply ExchangeReply
	if err != nil || status != http.StatusOK || json.Unmarshal(read, &reply) != nil || reply.Statement == "" {
		return ExchangeReply{}, refused
	}
	return reply, nil
}

// post sends the signed exchange and reads at most the exchange limit of its answer.
func (i *Issuer) post(ctx context.Context, address string, data []byte, signature string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, exchangeFor)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(HeaderSignature, signature)
	request.Header.Set(HeaderContract, ContractVersion)
	response, err := (&http.Client{Transport: i.options.Network, Timeout: exchangeFor}).Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = response.Body.Close() }()
	read, err := readLimited(response.Body, exchangeLimit)
	return read, response.StatusCode, err
}

func oneTime() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}
