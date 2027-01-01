package chain

// Sentence is the one sentence that says the fix for a server or route code. It never names a key, a person or the
// body that was refused. A code this build does not know gets a sentence that points at the code itself.
func Sentence(code string) string {
	if sentence, ok := sentences()[code]; ok {
		return sentence
	}
	if sentence, ok := fr5Sentences()[code]; ok {
		return sentence
	}
	if sentence, ok := unblockSentences()[code]; ok {
		return sentence
	}
	if sentence, ok := operationSentences()[code]; ok {
		return sentence
	}
	if sentence, ok := gateSentences()[code]; ok {
		return sentence
	}
	return "This server refused the request with code " + code + "; look the code up in the Baori docs and fix what " +
		"it names."
}

func sentences() map[string]string {
	all := policySentences()
	for _, part := range []map[string]string{
		releaseSentences(), builderSentences(), routeSentences(), roadSentences(), passkeySentences(),
	} {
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
		"policy-ci-name-only": "Bind the CI identity exactly to its provider's stable ids (GitHub repository and " +
			"owner, CircleCI project, Buildkite pipeline) and a keyless one to its exact issuer, not to names alone.",
		"policy-ci-not-staging": "Scope the CI identity to test environments only; CI never signs for production.",
		"policy-test-key-change": "Sign this change with a presence key; the test key may only add people inside an " +
			"approved domain.",
		"policy-remove-needs-two": "Add a second presence signature from another person to remove someone else's " +
			"strict key.",
		"policy-webmail-domain":    "Use your company's own domain; a webmail domain cannot be approved as a reach domain.",
		"policy-person-unbound":    "Bind each key to a person the people map lists, then sign the policy again.",
		"policy-break-glass-chain": "Continue the break glass policy from the current policy's digest and sequence.",
		"policy-calls-duplicate":   "Keep one calls entry for each caller and callee pair, then sign the policy again.",
		"policy-calls-unknown-environment": "Name only environments the policy lists in calls, then sign the policy " +
			"again.",
		"policy-runs-over-limit": "Lower max_runs_per_day to the plan's limit, then sign the policy again.",
		CodePolicyUnknown:        "Send the trust policy straight to this server with baori policy:send, then sync again.",
		"policy-sequence-mismatch": "Name the digest and sequence of the same accepted policy in the desired state, " +
			"then release again.",
	}
}

func releaseSentences() map[string]string {
	return map[string]string{
		CodeReleaseDigestMismatch:   "Send the release bundle whose digest the desired state names, then sync again.",
		CodeReleasePolicyUnknown:    "Send the trust policy the release names with baori policy:send, then sync again.",
		CodeReleaseOutsidePolicy:    "Sign the release with a key the policy it names lists, then release again.",
		CodeReleaseWrongEnvironment: "Release for this server's own application and environment.",
		CodeReleaseTestKeyScope:     "Sign releases for strict environments with a strict key, then release again.",
		CodeReleaseRoad:             "Release through the road the trust policy sets for this environment.",
		CodeReleaseSequenceOlder:    "Release again with a sequence above the last release of this environment.",
		CodeReleaseProjectionDiffers: "Rebuild the image from the released source so its projection matches the " +
			"release, then release again.",
		CodeReleaseImageNotTarget:   "Release with the target this server runs, or change the target in the project.",
		CodeApprovalSignerOutside:   "Sign the approval with a strict presence key the current policy lists.",
		CodeApprovalBinding:         "Sign an approval for this application, environment and policy digest, then sync again.",
		CodeApprovalReplayed:        "Sign a new approval with a sequence above the last one this server accepted.",
		CodeApprovalExpired:         "Sign a new approval; this one is older than the policy allows.",
		CodeProductionNoCosignature: "Have a second person co-sign the production release, then release again.",
		CodeProductionPresenceKeysShort: "Add the presence keys production needs to the trust policy, then " +
			"release again.",
		CodeProductionBreakGlassHold: "Wait until the break glass hold ends, then release to production again.",
		CodeProductionTwoPerson:      "Have a person other than the author approve the production release.",
		CodeProductionAuthorUnmatched: "Link every commit author of the release to a person in the people map, " +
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
		"builder-host-reachable": "The build network reached this server on port 8444, 2375 or 2376, or the check " +
			"could not finish; close those ports to the build network or let the Docker engine isolate its " +
			"gateway, then sync again.",
		CodeStateNotWritable: "Make the connector's state volume writable, then sync again.",
	}
}

func routeSentences() map[string]string {
	return map[string]string{
		CodeDigestMismatch:   "Send the body whose sha256 the path names.",
		CodeBadBundle:        "Send a signed Sigstore bundle v0.3 as the body or header the route names.",
		CodeWrongMediaType:   "Send the body with the media type the route names.",
		CodeSignerNotTrusted: "Sign with a key the trust policy on this server lists.",
		CodeChainRefused:     "Fix what the chain code names, sign again and send it again.",
		CodeBodyTooLarge:     "Send a body within the route's size limit.",
		CodeTooManyUploads:   "Wait a minute, then send it again.",
	}
}

func roadSentences() map[string]string {
	return map[string]string{
		CodeDesiredOutsidePolicy:    "Sign the desired state with a key the current trust policy lists, then send it again.",
		CodeDesiredOtherEnvironment: "Send the desired state to the server of the environment it names.",
		CodeDesiredOtherServer: "This desired state is for another server. Run baori policy:send --to this server's " +
			"address, then release again.",
		CodeDesiredOldSequence: "Release again with a sequence above the last desired state this server took.",
		CodeRootLowerSerial:    "Send a trusted root with a serial above the one this server holds.",
		CodeRootExpired:        "Send a trusted root that has not expired yet.",
		CodeRootNotChained:     "Send a trusted root that Sigstore's own root signs.",
		CodePeopleNotInPolicy:  "Send the people document whose digest the trust policy names for its environment.",
		CodeRollbackNotApproved: "Roll back only to an earlier release approved for this environment that the " +
			"server still holds.",
		CodeRollbackNotPerson:     "Sign the rollback yourself with your presence key; a test key or CI cannot roll back.",
		CodeRollbackOldSequence:   "Run baori rollback again so it signs a newer request.",
		CodeRollbackStale:         "Run baori rollback again; this request is too old.",
		CodeRollbackPolicyChanged: "Run baori rollback again under the trust policy this server holds now.",
		CodePlanLimitEnvironments: "Your plan allows fewer environments than this names. Remove one or upgrade.",
		CodeKeyPausedRemoval:      "Use another key; this key is being removed and cannot release to production.",
		CodeC9FieldRefused:        "Update Egret; this server takes only the Egret statement and its key rotation.",
		CodeStatementKeyOnly:      "Rotate only Egret's statement key through Egret.",
		CodeStatementOld:          "Let Egret send a newer statement; this one is not newer than the last.",
		CodeStatementExpired:      "Let Egret send a fresh statement; this one has expired.",
	}
}

func passkeySentences() map[string]string {
	return map[string]string{ //nolint:gosec // refusal sentences; the passkey codes name codes, not credentials
		CodeGoLiveNoPasskey:       "Open the Go live page on this server and confirm the release with your passkey.",
		CodeGoLiveNotWaiting:      "Release to production first; this release is not waiting to go live.",
		CodeWideningNotWaiting:    "Send the trust policy again; this change is not waiting for you.",
		CodePasskeyNotRegistered:  "Add this passkey to the server with a new enrol code, then try again.",
		CodePasskeyChallengeSpent: "Reload the page and confirm again; each confirmation is used once.",
		CodePasskeyRefused:        "Confirm again with the passkey you added to this server.",
		CodePasskeyEnrolCode:      "Ask for a new enrol code on the server; this one is used or older than 10 minutes.",
		CodeViewLinkUsed:          "Open the view again from Egret; each link works once.",
		CodeViewLinkExpired:       "Open the view again from Egret; the link lasts one minute.",
		CodeViewLinkInQuery:       "Open the view from Egret's page; a link in the address is refused.",
		CodeViewPersonNotInPolicy: "Ask a key holder to add you to the trust policy, then open the view again.",
		CodeViewLinkBad:           "Open the view again from Egret; this link did not check.",
	}
}

// fr5Sentences are the sentences of the FR-5 codes, kept apart from sentences() so the frozen FR-11 count stays.
func fr5Sentences() map[string]string {
	return map[string]string{
		CodeFirstPolicyNoSetting: "This server has no first policy digest set. Run baori deploy again so it sets " +
			"BAORI_TRUST_POLICY_DIGEST, then send the policy.",
		CodeFirstPolicyDigestMismatch: "Send the first policy whose digest baori deploy set on this server, or run " +
			"baori deploy again.",
		CodeFirstPolicyAlreadyEnrolled: "This server already holds a trust policy. Change it with baori policy:send " +
			"signed under the policy in force.",
		CodeDeployPinMismatch: "Deploy only the runtime this Baori version pins. Update Baori, then run baori " +
			"deploy again.",
		CodeRollbackTargetPulled:   "Pick another release; this one was pulled and never serves again.",
		CodeRollbackExpired:        "Run baori rollback again; this request expired.",
		CodeRollbackNotServing:     "Run baori rollback again; the serving release changed after the request was signed.",
		CodePullNotPerson:          "Sign the pull yourself with your presence key; a test key or CI cannot pull a release.",
		CodePullUnknownRelease:     "Pull only a release this environment approved that the server still holds.",
		CodePullServingRelease:     "This release is serving now. Roll back or release another one first, then pull it.",
		CodePullExpired:            "Run baori pull again; this request expired.",
		CodePullPolicyChanged:      "Run baori pull again under the trust policy this server holds now.",
		CodeRunLogUnsigned:         "Read the run log with baori logs, which signs the read.",
		CodeRunLogNotAllowed:       "Read the run log with a key the trust policy allows to release to this environment.",
		CodeRunLogExpired:          "Run baori logs again; this read expired.",
		CodeRunLogReplay:           "Run baori logs again; each read works once.",
		CodeViewLinkPurposeRetired: "Open the names view from Egret; the changes view is gone.",
		CodeReleaseCIProduction:    "Release to production from your own laptop; CI only releases to test.",
		CodeReleaseCIPrompt:        "Run baori release --ci with every answer given as a flag, or run it on your laptop.",
		CodeDesiredReleasePulled:   "This release was pulled and never serves again. Release another one.",
		CodePullNotServing:         "Run baori pull again; the serving release changed after the request was signed.",
	}
}

// unblockSentences are the sentences of the codes the egret unblock change adds, kept apart so the frozen counts stay.
func unblockSentences() map[string]string {
	return map[string]string{
		CodeConfigInvalid: "Fix what the detail code names in the config version, then sign it and send it again.",
		CodeConfigNotOwner: "Have the owner sign this config version with a strict presence key. It widens the " +
			"settings, or its kind of change is unknown.",
		CodeConfigOtherEnvironment: "Send the config version to the environment it names.",
		CodeConfigUnknownEnvironment: "Add the environment to the trust policy first, or send the config version to " +
			"an environment the policy holds.",
		CodeConfigSequenceStale: "Sign a new config version with a sequence above the last one this environment " +
			"applied.",
		CodeConfigChainBroken: "Set previous to the digest of the config version this environment applied, then " +
			"sign it again.",
		CodeConfigUnfit:              "Change the setting the detail code names so it fits the release, then sign it again.",
		CodeLocationNeedsPerson:      "Sign the location request yourself with your presence key. Production needs a person.",
		CodeLocationOtherLocation:    "Send the location request to the location it names.",
		CodeLocationOtherEnvironment: "Attach only an environment the location request names.",
		CodeLocationRequestExpired:   "Sign a new location request. This one expired.",
		CodeLocationRequestReplayed:  "Sign a new location request. Each request works once.",
		CodeLocationDriverFailed: "A cloud step failed. Check the deploy target's access, then send the request " +
			"again. Nothing is made twice.",
		CodeStatementAudienceMismatch: "Let Egret send a statement for this server and project. This one names " +
			"another.",
	}
}

// gateSentences are the sentences of GateCodes, the location gate's role and deploy codes.
func gateSentences() map[string]string {
	return map[string]string{
		CodeLocationRoleMissing: "Set BAORI_LOCATION_ROLE_ARN and BAORI_LOCATION_EXTERNAL_ID on the connector to the " +
			"customer role and its external id, then send the request again.",
		CodeLocationRoleRefused: "Let the customer role trust this connector with the external id it was given, then " +
			"send the request again.",
		CodeLocationNotAttached: "Attach the environment to this location first, then send the request again.",
		CodeActionOffList: "Name only pull, verify-image, start, replace, health and report in the desired state. " +
			"Nothing ran.",
		CodeGateImageKeyMissing: "This gate has no key to check images with, so nothing was deployed. Set " +
			"BAORI_IMAGE_KEY on the connector to your cosign public key, start it again, then send the deploy again.",
		CodeGateImageKeyWrong: "The image was not signed with the key this gate trusts, so nothing was deployed. Sign " +
			"it with that key, or set BAORI_IMAGE_KEY on the connector to the key that signed it.",
		CodeDesiredOtherLocation: "This desired state is for another place. A location gate takes one that names its " +
			"location, and a plain server one that names none. Release again to the address you mean.",
		CodeLocationShared: "Two locations hold this environment, so nothing was changed. Attach one of them under " +
			"another environment name, then drop its old record as docs/drivers/aws.md says.",
		CodeLocationUnclaimed: "This environment was made before environments had an owner. If it is yours, run baori " +
			"deploy --claim-environment once. If not, attach under another environment name.",
		CodeRetryNextSync: "Nothing changed. The next sync tries this release again.",
	}
}

// operationSentences are the sentences of OperationCodes, the location gate's operations route.
func operationSentences() map[string]string {
	return map[string]string{
		CodeGateOperationNotOffered: "This gate does not offer that operation. Ask only for one its contract lists.",
		CodeGateCallerNotAllowed:    "Only a person may ask this. Sign it with a person's key of the trust policy.",
		CodeGateEgretAccessEnded: "Egret's access to this gate has ended. A person can restore it with a signed " +
			"request.",
		CodeGateOtherServer:     "Send the request to the server it names.",
		CodeGateRequestExpired:  "Sign the request again. It works for at most 300 seconds from when it was signed.",
		CodeGateRequestReplayed: "Sign the request again with a new nonce. Each request works once.",
		CodeGateRequestOld: "A newer request already set this, so nothing was changed. Sign the request again if you " +
			"still want it.",
		CodeGateIdempotencyMismatch: "This idempotency key was used for another wish. Sign the request with a new key.",
		CodeGateRunsWaiting: "Runs are still waiting, so nothing was removed. Let them finish or cancel them, then " +
			"ask again.",
		CodeGatePinLimit: "Runs wait on as many older versions as this gate keeps. Choose to keep or cancel one, " +
			"then ask again.",
	}
}
