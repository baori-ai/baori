package peers

import (
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// Prefix is the one route that serves calls between agents: POST /peers/<entry>.
const Prefix = "/peers/"

// Pattern is the ServeMux pattern the callee mounts the inbound handler on.
const Pattern = "POST " + Prefix + "{entry...}"

// The headers a call and its reply carry beside the body.
const (
	SignatureHeader   = "Baori-Signature"
	EnvironmentHeader = "Baori-Environment"
)

// AnswerWithin is the B25 rule a call follows: the callee answers within 25 s, or with 202 and a way to follow.
const AnswerWithin = 25 * time.Second

// The refusals of a reply.
var (
	ErrUnsignedReply = errors.New("the callee's reply carries no signature")
	ErrBadReply      = errors.New("the callee's reply does not verify")
)

// target is what a call's signature names in place of a path: the callee's environment and the entry, so a call
// signed for one runtime is refused by every other.
func target(callee, entry string) string {
	return callee + " " + Prefix + EntryName(entry)
}

// replyMethod is what a reply's signature names in place of a method: the status it answers with.
func replyMethod(status int) string {
	return "REPLY " + strconv.Itoa(status)
}

func readSignature(header http.Header) (egret.Signature, bool) {
	var sig egret.Signature
	raw := header.Get(SignatureHeader)
	if raw == "" || json.Unmarshal([]byte(raw), &sig) != nil {
		return egret.Signature{}, false
	}
	return sig, true
}

func writeSignature(header http.Header, sig egret.Signature) {
	encoded, _ := json.Marshal(sig)
	header.Set(SignatureHeader, string(encoded))
}

// verifyReply checks a reply against the callee's key: it answers this call's nonce and target with the status it
// came with, and its body is the one signed.
func verifyReply(public *ecdsa.PublicKey, header http.Header, status int, body []byte, want egret.Signature,
	now time.Time,
) error {
	sig, ok := readSignature(header)
	if !ok {
		return ErrUnsignedReply
	}
	if sig.Nonce != want.Nonce || sig.Path != want.Path || sig.Method != replyMethod(status) {
		return ErrBadReply
	}
	if egret.VerifyRequest(public, sig, body, now, nil) != nil {
		return ErrBadReply
	}
	return nil
}
