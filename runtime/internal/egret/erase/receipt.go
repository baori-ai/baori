package erase

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// erasedPart is one part's line on the receipt; a part that failed carries one failed record and the next step.
func erasedPart(target Target, name string, removed int, err error) contract.EraseReceiptErasedPartDef {
	erased := contract.EraseReceiptErasedPartDef{Part: contract.Name(name), Erased: int64(max(removed, 0))}
	if err != nil {
		slog.Warn("an erase could not reach a part; it is listed as failed on the receipt",
			"request", target.Ref, "part", name, "error", err)
		next := "The " + name + " part could not be erased. Fix what the server log names for this request, " +
			"then send a new erase request."
		erased.Failed, erased.NextStep = 1, &next
	}
	return erased
}

// merged lists each part name once, in the order first seen, adding the counts of parts with the same name.
func merged(parts []contract.EraseReceiptErasedPartDef) []contract.EraseReceiptErasedPartDef {
	out := make([]contract.EraseReceiptErasedPartDef, 0, len(parts))
	for _, part := range parts {
		at := slices.IndexFunc(out, func(p contract.EraseReceiptErasedPartDef) bool { return p.Part == part.Part })
		if at < 0 {
			out = append(out, part)
			continue
		}
		out[at].Erased += part.Erased
		out[at].Failed += part.Failed
		if out[at].NextStep == nil {
			out[at].NextStep = part.NextStep
		}
	}
	return out
}

// fingerprint is the salted fingerprint a receipt names the target by: an HMAC under the server's salt of the scope
// and the case fingerprint, or of the scope and the subject's kind and id.
func fingerprint(salt []byte, target Target) contract.Digest {
	named := target.Fingerprint
	if target.Scope == ScopeSubject {
		named = target.Subject.Kind + "\x00" + target.Subject.ID
	}
	mac := hmac.New(sha256.New, salt)
	mac.Write([]byte(target.Scope + "\x00" + named))
	return contract.Digest("sha256:" + hex.EncodeToString(mac.Sum(nil)))
}
