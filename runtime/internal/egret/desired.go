package egret

import "encoding/json"

// DesiredState is the document Egret signs to say what should run in one environment, version 1: the release digest
// over the exact release.json bytes, the content-addressed reference to the release's Sigstore bundle, the target
// platform, the current signed trust policy, the newest trusted root by digest, the image digest and the registry it
// comes from, the hashes and versions of what it carries, the company state, an optional target connector version, the
// cosign simple-signing payload and its signature made with the customer key, the closed-list actions to apply, the
// freshness inside the signed bytes and the contract version. It travels as a DSSE envelope with payload type
// application/vnd.baori.c9.desired-state.v1+json and is the desired-state.json shape of the connector protocol.
type DesiredState struct {
	Environment       string         `json:"environment"`
	ReleaseDigest     string         `json:"release_digest"`
	SigstoreBundleRef BundleRef      `json:"sigstore_bundle_ref"`
	TargetPlatform    string         `json:"target_platform"`
	TrustPolicy       TrustPolicyRef `json:"trust_policy"`
	TrustedRootRef    RootRef        `json:"trusted_root_ref"`
	ImageDigest       string         `json:"image_digest,omitempty"`
	Registry          string         `json:"registry"`
	ImageSignature    string         `json:"image_signature"`
	ImagePayload      string         `json:"image_payload"`
	ProjectionHash    string         `json:"projection_hash"`
	ConfigVersion     string         `json:"config_version"`
	PolicyVersion     string         `json:"policy_version"`
	SnapshotVersion   string         `json:"snapshot_version"`
	CompanyState      string         `json:"company_state"`
	ConnectorVersion  string         `json:"connector_version,omitempty"`
	Actions           []Action       `json:"actions"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// BundleRef is the content-addressed reference to a Sigstore bundle: the digest of its exact bytes and its media type.
// It is $defs.sigstoreBundleRef of common.json.
type BundleRef struct {
	Digest    string `json:"digest"`
	MediaType string `json:"media_type"`
}

// TrustPolicyRef names the current trust policy a desired state points at: the digest of its exact payload bytes and
// its sequence. The policy itself never travels in a desired state, because it holds personal data.
type TrustPolicyRef struct {
	Digest   string `json:"digest"`
	Sequence int64  `json:"sequence"`
}

// RootRef names a trusted root: its serial, which only rises, its expiry and the digest of its exact bytes. It is
// $defs.trustedRootRef of common.json.
type RootRef struct {
	Serial    int64  `json:"serial"`
	ExpiresAt string `json:"expires_at"`
	Digest    string `json:"digest"`
}

// PermissionSnapshot is the document Egret signs to say which grants an environment holds, in identifiers alone, with
// its own version, the freshness inside the signed bytes and the contract version. The connector tracks its sequence
// independently of the desired state. It travels as a DSSE envelope with payload type
// application/vnd.baori.c9.permission-snapshot.v1+json and is the permission-snapshot.json shape.
type PermissionSnapshot struct {
	Environment string   `json:"environment"`
	Version     string   `json:"version"`
	Grants      []string `json:"grants"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// CallsList is the who-may-call-whom list Egret signs: its issuer, the entries and the freshness inside the signed
// bytes. It travels as a DSSE envelope with payload type application/vnd.baori.c9.calls-list.v1+json and is the
// calls-list.json shape; the connector reads it to check its shape and hands the envelope on as received.
type CallsList struct {
	Issuer  string            `json:"iss"`
	Entries []json.RawMessage `json:"entries"`
	Freshness
	ContractVersion string `json:"contract_version"`
}

// TrustedRootDocument is a newer Sigstore trusted root offered through C9: the root file as standard base64 of its
// exact bytes. It travels as a DSSE envelope with payload type application/vnd.baori.c9.trusted-root.v1+json and is
// the trusted-root.json shape.
type TrustedRootDocument struct {
	TrustedRoot string `json:"trusted_root"`
	Freshness
	ContractVersion string `json:"contract_version"`
}
