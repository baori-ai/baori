package vendorwire

import (
	"net/http"
	"slices"
	"strings"
)

// The causes a 403 answer can name. NoCause is an answer that says nothing a person can act on.
const (
	NoCause Cause = iota
	MissingScope
	ForbiddenRecord
)

// Cause is why a far side refused a call whose sign-in it took.
type Cause int

// scopeWords and recordWords are how vendors name each cause: OAuth's own insufficient_scope, then the words of the
// packages' vendors.
func scopeWords() []string {
	return []string{
		"insufficient_scope", "missing_scope", "access_token_scope_insufficient", "insufficient authentication scopes",
		"missing scope", "missing required scope", "required scopes",
	}
}

func recordWords() []string {
	return []string{
		"not a member", "bot was blocked", "bot was kicked", "not accessible by", "not have permission",
		"n't have permission", "insufficient permission", "not have access", "n't have access", "no access to",
		"not allowed to access",
	}
}

// ForbiddenCause reads which cause a 403 answer names, in its sign-in challenge or its body. It gives only the kind,
// so no word of the vendor's goes further.
func ForbiddenCause(header http.Header, data []byte) Cause {
	said := strings.ToLower(header.Get("WWW-Authenticate") + "\n" + string(data))
	named := func(words []string) bool {
		return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(said, word) })
	}
	switch {
	case named(scopeWords()):
		return MissingScope
	case named(recordWords()):
		return ForbiddenRecord
	}
	return NoCause
}
