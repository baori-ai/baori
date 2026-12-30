package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const mostBytes = 2 * 1024 * 1024

// request is what Baori asks, once it was read and checked. bytes is nil when only the public key is asked.
type request struct {
	keyID  string
	bytes  []byte
	reason string
}

// readRequest reads the one request line. More than one line, or more than Baori ever sends, is refused. Nothing here
// touches a key.
func readRequest(in io.Reader) (request, error) {
	read, err := io.ReadAll(io.LimitReader(in, mostBytes+1))
	line := bytes.TrimSuffix(read, []byte("\n"))
	if err != nil || len(read) > mostBytes || bytes.ContainsRune(line, '\n') {
		return request{}, badRequest()
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &fields) != nil || string(fields["protocol"]) != "1" {
		return request{}, badRequest()
	}
	delete(fields, "protocol")
	words := map[string]string{}
	for name, raw := range fields {
		var word *string
		if json.Unmarshal(raw, &word) != nil || word == nil {
			return request{}, badRequest()
		}
		words[name] = *word
	}
	return requestOf(words)
}

func requestOf(words map[string]string) (request, error) {
	keyID, named := words["key_id"]
	if named && !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(keyID) {
		return request{}, badRequest()
	}
	switch {
	case words["op"] == "public-key" && onlyHas(words, "op", "key_id"):
		return request{keyID: keyID}, nil
	case words["op"] == "sign" && named && onlyHas(words, "op", "key_id", "payload_type", "pae_base64"):
		return signRequest(keyID, words)
	default:
		return request{}, badRequest()
	}
}

func onlyHas(words map[string]string, names ...string) bool {
	known := 0
	for _, name := range names {
		if _, there := words[name]; there {
			known++
		}
	}
	return known == len(words)
}

// signRequest reads the payload type and the body out of the exact bytes, so what the person is shown is never what
// was only announced.
func signRequest(keyID string, words map[string]string) (request, error) {
	signed, err := base64.StdEncoding.Strict().DecodeString(words["pae_base64"])
	if err != nil || words["pae_base64"] == "" || words["payload_type"] == "" {
		return request{}, badRequest()
	}
	kind, body, ok := signedParts(string(signed))
	title, known := payloadTitles()[kind]
	if !ok || !known || kind != words["payload_type"] {
		return request{}, badPayload()
	}
	digest := sha256.Sum256([]byte(body))
	reason := "sign the Baori " + title + " " + hex.EncodeToString(digest[:])[:12]
	return request{keyID: keyID, bytes: signed, reason: reason}, nil
}

// signedParts takes the exact bytes of a DSSE signature apart: DSSEv1, then each part after its length.
func signedParts(signed string) (kind, body string, ok bool) {
	rest, version := strings.CutPrefix(signed, "DSSEv1 ")
	kind, rest, first := sized(rest)
	rest, space := strings.CutPrefix(rest, " ")
	body, rest, second := sized(rest)
	return kind, body, version && first && space && second && rest == ""
}

func sized(from string) (part, rest string, ok bool) {
	word, rest, found := strings.Cut(from, " ")
	size, err := strconv.Atoi(word)
	if !found || err != nil || strconv.Itoa(size) != word || size < 0 || size > len(rest) {
		return "", "", false
	}
	return rest[:size], rest[size:], true
}
