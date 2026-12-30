package egret

// DesiredState is the document the person's laptop signs to say what should run in one environment, version 1: the
// release digest over the exact release.json bytes, the content-addressed reference to the release's Sigstore bundle,
// the target platform, the current signed trust policy, the newest trusted root by digest, the image digest and the
// registry it comes from, the hashes and versions of what it carries, an optional target connector version, the cosign
// simple-signing payload and its signature made with the customer key (both empty for a release the server builds from
// source), the closed-list actions to apply, the freshness inside the signed bytes and the contract version. It
// carries no company state (that is the Egret statement's). It travels only on the runtime road, as a DSSE envelope
// with payload type application/vnd.baori.c9.desired-state.v1+json, and is the desired-state.json shape. Server is the
// id of the server it is for: the server fingerprint the connector prints, as 64 lowercase hex characters; the road
// refuses a desired state for another server with desired-other-server. Location is the location of the gate it is for,
// empty for a plain server; one for another place is refused with desired-other-location.
type DesiredState struct {
	Environment       string         `json:"environment"`
	Server            string         `json:"server"`
	Location          string         `json:"location,omitempty"`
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

// TrustedRootDocument is a newer Sigstore trusted root offered through C9: the root file as standard base64 of its
// exact bytes. It travels as a DSSE envelope with payload type application/vnd.baori.c9.trusted-root.v1+json and is
// the trusted-root.json shape.
type TrustedRootDocument struct {
	TrustedRoot string `json:"trusted_root"`
	Freshness
	ContractVersion string `json:"contract_version"`
}
