package dsse

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxSignatures bounds the signatures one envelope may carry, so a crafted envelope cannot make Verify try many keys.
const maxSignatures = 8

// PAE is the DSSE v1 pre-authentication encoding: "DSSEv1 <len type> <type> <len body> <body>", lengths in ASCII
// decimal. A signature always covers these bytes, never the payload alone.
func PAE(payloadType string, payload []byte) []byte {
	head := "DSSEv1 " + strconv.Itoa(len(payloadType)) + " " + payloadType + " " + strconv.Itoa(len(payload)) + " "
	out := make([]byte, 0, len(head)+len(payload))
	out = append(out, head...)
	return append(out, payload...)
}

// StrictBase64 decodes standard base64 with padding and refuses anything else, line breaks included.
func StrictBase64(s string) ([]byte, bool) {
	if strings.ContainsAny(s, "\r\n") {
		return nil, false
	}
	out, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, false
	}
	return out, true
}

// IsCompactJWS reports whether the trimmed text has the three dot-separated base64url parts of a compact JWS.
func IsCompactJWS(text string) bool {
	parts := strings.Split(strings.TrimSpace(text), ".")
	if len(parts) != 3 || parts[0] == "" {
		return false
	}
	for _, part := range parts {
		for _, r := range part {
			if !isBase64URL(r) {
				return false
			}
		}
	}
	return true
}

func isBase64URL(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

// parsed is an envelope after its shape checks: the payload type, the decoded payload and the decoded signatures.
type parsed struct {
	payloadType string
	payload     []byte
	signatures  []parsedSignature
}

type parsedSignature struct {
	keyID string
	sig   []byte
}

// parseEnvelope reads the shape of an envelope without reading its payload: a compact JWS is jws-refused, anything
// else that is not a DSSE envelope with a payload type, a base64 payload and one to eight signatures is
// malformed-envelope. Field names match exactly, never case-insensitively.
func parseEnvelope(raw []byte) (*parsed, *Refusal) {
	if !utf8.Valid(raw) {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	if IsCompactJWS(string(raw)) {
		return nil, Refuse(CodeJWSRefused)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	env, ok := shapeOf(fields)
	if !ok {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	return env, nil
}

func shapeOf(fields map[string]json.RawMessage) (*parsed, bool) {
	var payloadType, payload string
	var signatures []map[string]json.RawMessage
	if !field(fields, "payloadType", &payloadType) || !field(fields, "payload", &payload) ||
		!field(fields, "signatures", &signatures) {
		return nil, false
	}
	body, ok := StrictBase64(payload)
	if !ok || len(signatures) == 0 || len(signatures) > maxSignatures {
		return nil, false
	}
	env := &parsed{payloadType: payloadType, payload: body}
	for _, one := range signatures {
		sig, ok := signatureOf(one)
		if !ok {
			return nil, false
		}
		env.signatures = append(env.signatures, sig)
	}
	return env, true
}

func signatureOf(fields map[string]json.RawMessage) (parsedSignature, bool) {
	var keyID, sig string
	if _, named := fields["keyid"]; named && !field(fields, "keyid", &keyID) {
		return parsedSignature{}, false
	}
	if !field(fields, "sig", &sig) {
		return parsedSignature{}, false
	}
	bytes, ok := StrictBase64(sig)
	if !ok || len(bytes) == 0 {
		return parsedSignature{}, false
	}
	return parsedSignature{keyID: keyID, sig: bytes}, true
}

// field decodes one present, non-null field into out.
func field(fields map[string]json.RawMessage, name string, out any) bool {
	value, ok := fields[name]
	if !ok || string(value) == "null" {
		return false
	}
	return json.Unmarshal(value, out) == nil
}
