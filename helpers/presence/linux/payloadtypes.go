package main

// payloadTitles is what each payload type Baori signs is called when the PIN is asked. A type that is not here is
// never signed.
func payloadTitles() map[string]string {
	return map[string]string{
		"application/vnd.baori.release.v1+json":                "release",
		"application/vnd.baori.trust-policy.v1+json":           "trust policy",
		"application/vnd.baori.receipt.v1+json":                "receipt",
		"application/vnd.baori.c9.desired-state.v1+json":       "desired state",
		"application/vnd.baori.c9.permission-snapshot.v1+json": "permission snapshot",
		"application/vnd.baori.c9.sync-call.v1+json":           "sync call",
		"application/vnd.baori.c9.observed-state.v1+json":      "observed state",
		"application/vnd.baori.c9.key-rotation.v1+json":        "key rotation",
		"application/vnd.baori.c9.trusted-root.v1+json":        "trusted root",
		"application/vnd.baori.c9.identity-statement.v1+json":  "identity statement",
		"application/vnd.baori.c9.confirmation.v1+json":        "confirmation",
		"application/vnd.baori.approval-statement.v1+json":     "approval",
		"application/vnd.baori.erase-request.v1+json":          "request to erase a person's data",
		"application/vnd.baori.c9.egret-statement.v1+json":     "Egret statement",
		"application/vnd.baori.people-document.v1+json":        "list of people",
		"application/vnd.baori.rollback-request.v1+json":       "rollback",
		"application/vnd.baori.c9.view-link.v1+json":           "view link",
		"application/vnd.baori.pull-request.v1+json":           "pull of a release",
		"application/vnd.baori.run-log-read.v1+json":           "read of run logs",
		"application/vnd.baori.licence.v1+json":                "licence",
		"application/vnd.baori.config-version.v1+json":         "config version",
		"application/vnd.baori.location-request.v1+json":       "location request",
		"application/vnd.baori.gate-request.v1+json":           "gate request",
		"application/vnd.baori.crypto-export.v1+json":          "export of keys",
	}
}
