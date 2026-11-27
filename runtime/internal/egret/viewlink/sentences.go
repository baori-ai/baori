package viewlink

import "github.com/baori-ai/baori/runtime/internal/egret/chain"

// The codes the view page shows that no server route answers: the passkey prompt cancelled in the browser, the page
// opened with no Egret window behind it, a view that could not finish, and a server not set up for viewing links.
const (
	CodePasskeyCancelled = "passkey-cancelled"
	CodeOpenedAlone      = "opened-without-egret"
	CodeFailed           = "failed"
	CodeNotSetUp         = "view-not-set-up"
)

// Sentences are the plain sentences the view page shows, one per code it can meet. A used or an expired link reads
// the same, so the page never says which.
func Sentences() map[string]string {
	usedOrExpired := "This link was used or has expired. Ask Egret for a new one."
	return map[string]string{
		chain.CodeViewLinkUsed:    usedOrExpired,
		chain.CodeViewLinkExpired: usedOrExpired,
		chain.CodeViewLinkInQuery: "Open this from Egret. A link in the page address is refused, " +
			"so ask Egret for a new one.",
		chain.CodeViewLinkBad: "This link did not check. Ask Egret for a new one.",
		chain.CodeViewLinkPurposeRetired: "This server no longer shows changes. Ask Egret for a link to see " +
			"names.",
		chain.CodeViewPersonNotInPolicy: "You are not in this server's current trust policy, so it shows you " +
			"nothing. Ask a key holder to add you.",
		chain.CodePasskeyNotRegistered: "Your passkey is not added to this server. Add it with an enrol code, " +
			"then ask Egret for a new link.",
		chain.CodePasskeyRefused:        "Your passkey did not check on this server. Ask Egret for a new link and try again.",
		chain.CodePasskeyChallengeSpent: "This passkey answer was already used. Ask Egret for a new link and try again.",
		chain.CodeTooManyUploads:        "Too many tries from your address. Wait a minute, then ask Egret for a new link.",
		chain.CodeBodyTooLarge:          "The passkey answer was too large. Ask Egret for a new link and try again.",
		CodePasskeyCancelled:            "Passkey cancelled. Nothing was shown. Choose Show to try again.",
		CodeOpenedAlone:                 "Open this from Egret. This page shows names only when Egret opens it.",
		CodeFailed:                      "The view could not finish. Check the connector log, then ask Egret for a new link.",
		CodeNotSetUp: "This server is not set up for viewing links yet. Ask the server owner " +
			"to set Egret's address.",
	}
}

// sentenceOf is the page sentence of a code, and the failed sentence for a code the page has none for.
func sentenceOf(code string) string {
	if sentence, ok := Sentences()[code]; ok {
		return sentence
	}
	return Sentences()[CodeFailed]
}
