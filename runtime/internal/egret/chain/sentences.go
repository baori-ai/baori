package chain

// Sentence is the one sentence that says the fix for a server or route code. It never names a key, a person or the
// body that was refused. A code this build does not know gets a sentence that points at the code itself.
func Sentence(code string) string {
	if sentence, ok := sentences()[code]; ok {
		return sentence
	}
	return "This server refused the request with code " + code + "; look the code up in the Baori docs and fix what " +
		"it names."
}

func sentences() map[string]string {
	all := policySentences()
	for _, part := range []map[string]string{releaseSentences(), builderSentences(), routeSentences()} {
		for code, sentence := range part {
			all[code] = sentence
		}
	}
	return all
}

func policySentences() map[string]string {
	return map[string]string{
		"policy-signer-outside": "Sign the trust policy with a key the current policy lists, then send it again.",
		"policy-signatures-short": "Collect the signatures the current policy requires on the trust policy, " +
			"then send it again.",
		"policy-sequence-skipped":  "Make the policy's sequence one more than the current policy's, then sign it again.",
		"policy-previous-mismatch": "Set previous to the digest of the current policy, then sign it again.",
		"policy-expiry-too-long":   "Set expires_at at most 12 months after created_at, then sign it again.",
		"policy-key-removed":       "Use a key that was never removed from the policy; a removed key never signs again.",
		"policy-widening-one-signature": "Add a second presence signature from another production key holder, " +
			"because this change widens the policy.",
		"policy-strict-without-presence": "Give every strict key presence true, or scope it to test only.",
		"policy-presence-keys-short": "Keep at least the minimum number of presence keys production needs in the " +
			"policy.",
		"policy-ci-name-only":   "Bind the CI identity to its stable ids (repository and owner ids), not to names alone.",
		"policy-ci-not-staging": "Scope the CI identity to test environments only; CI never signs for production.",
		"policy-test-key-change": "Sign this change with a presence key; the test key may only add people inside an " +
			"approved domain.",
		"policy-remove-needs-two": "Add a second presence signature from another person to remove someone else's " +
			"strict key.",
		"policy-webmail-domain":    "Use your company's own domain; a webmail domain cannot be approved as a reach domain.",
		"policy-person-unbound":    "Bind each key to a person the people map lists, then sign the policy again.",
		"policy-break-glass-chain": "Continue the break glass policy from the current policy's digest and sequence.",
		CodePolicyUnknown:          "Send the trust policy straight to this server with baori policy:send, then sync again.",
		"policy-sequence-mismatch": "Name the digest and sequence of the same accepted policy in the desired state, " +
			"then release again.",
	}
}

func releaseSentences() map[string]string {
	return map[string]string{
		"release-digest-mismatch":   "Send the release bundle whose digest the desired state names, then sync again.",
		CodeReleasePolicyUnknown:    "Send the trust policy the release names with baori policy:send, then sync again.",
		"release-outside-policy":    "Sign the release with a key the policy it names lists, then release again.",
		"release-wrong-environment": "Release for this server's own application and environment.",
		"release-test-key-scope":    "Sign releases for strict environments with a strict key, then release again.",
		"release-road":              "Release through the road the trust policy sets for this environment.",
		"release-sequence-older":    "Release again with a sequence above the last release of this environment.",
		"release-projection-differs": "Rebuild the image from the released source so its projection matches the " +
			"release, then release again.",
		"release-image-not-target":  "Release with the target this server runs, or change the target in the project.",
		"approval-signer-outside":   "Sign the approval with a strict presence key the current policy lists.",
		"approval-binding":          "Sign an approval for this application, environment and policy digest, then sync again.",
		"approval-replayed":         "Sign a new approval with a sequence above the last one this server accepted.",
		"approval-expired":          "Sign a new approval; this one is older than the policy allows.",
		"production-no-cosignature": "Have a second person co-sign the production release, then release again.",
		"production-presence-keys-short": "Add the presence keys production needs to the trust policy, then " +
			"release again.",
		"production-break-glass-hold": "Wait until the break glass hold ends, then release to production again.",
		"production-two-person":       "Have a person other than the author approve the production release.",
		"production-author-unmatched": "Link every commit author of the release to a person in the people map, " +
			"then release again.",
		CodePolicyExpired: "Renew the trust policy with baori policy:send, then release to production again.",
	}
}

func builderSentences() map[string]string {
	return map[string]string{ //nolint:gosec // refusal sentences; builder-secret-read names a code, not a credential
		"builder-sandbox-missing": "Release with baori release --image until the sandbox runtime is installed.",
		CodeBuilderBusy:           "Wait for the running builds to finish; the build starts at the next sync.",
		"builder-timeout":         "Make the build finish within the builder's time limit, then release again.",
		"builder-quota":           "Keep the build inside the builder's CPU, memory and process limits.",
		"builder-host-refused":    "Remove the network call from the build; the builder reaches no host.",
		"builder-env-read":        "Remove the environment read from the build; the builder gives it no environment.",
		"builder-secret-read":     "Remove the secret read from the build; secrets are never in the builder.",
		"builder-disk-low":        "Free disk space on the server, then sync again.",
		"builder-scratch-full":    "Make the build write less than the builder's scratch limit.",
		"builder-failed":          "Fix the build so it passes locally with baori release, then release again.",
		CodeStateNotWritable:      "Make the connector's state volume writable, then sync again.",
	}
}

func routeSentences() map[string]string {
	return map[string]string{
		"digest-mismatch":    "Send the body whose sha256 the path names.",
		"bad-bundle":         "Send a signed Sigstore bundle v0.3 as the body or header the route names.",
		"wrong-media-type":   "Send the body with the media type the route names.",
		"signer-not-trusted": "Sign with a key the trust policy on this server lists.",
		CodeChainRefused:     "Fix what the chain code names, sign again and send it again.",
		CodeBodyTooLarge:     "Send a body within the route's size limit.",
		CodeTooManyUploads:   "Wait a minute, then send it again.",
	}
}
