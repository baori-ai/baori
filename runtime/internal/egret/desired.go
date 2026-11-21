package egret

// DesiredState is the document Egret signs to say what should run in one environment: the image digest and the
// registry it comes from, the hashes and versions of what it carries, the company state, an optional target connector
// version, the cosign simple-signing payload and its signature made with the customer key, the closed-list actions to
// apply, the issue time, the optional signing window (exp, nbf) and the contract version. It is the desired-state.json
// shape of the connector protocol.
type DesiredState struct {
	Environment      string   `json:"environment"`
	ImageDigest      string   `json:"image_digest"`
	Registry         string   `json:"registry"`
	ImageSignature   string   `json:"image_signature"`
	ImagePayload     string   `json:"image_payload"`
	ProjectionHash   string   `json:"projection_hash"`
	ConfigVersion    string   `json:"config_version"`
	PolicyVersion    string   `json:"policy_version"`
	SnapshotVersion  string   `json:"snapshot_version"`
	CompanyState     string   `json:"company_state"`
	ConnectorVersion string   `json:"connector_version,omitempty"`
	Actions          []Action `json:"actions"`
	IssuedAt         int64    `json:"iat"`
	Expires          int64    `json:"exp,omitempty"`
	NotBefore        int64    `json:"nbf,omitempty"`
	ContractVersion  string   `json:"contract_version"`
}

// PermissionSnapshot is the document Egret signs to say which grants an environment holds, in identifiers alone, with
// its own version, issue time and contract version. The connector tracks its sequence number independently of the
// desired state. It is the permission-snapshot.json shape of the connector protocol.
type PermissionSnapshot struct {
	Environment     string   `json:"environment"`
	Version         string   `json:"version"`
	Grants          []string `json:"grants"`
	IssuedAt        int64    `json:"iat"`
	Expires         int64    `json:"exp,omitempty"`
	NotBefore       int64    `json:"nbf,omitempty"`
	ContractVersion string   `json:"contract_version"`
}
