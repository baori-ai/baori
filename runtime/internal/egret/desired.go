package egret

// DesiredState is the document Egret signs to say what should run in one environment: the image digest and the
// registry it comes from, the hashes and versions of what it carries, the company state, an optional target connector
// version, the detached image signature made with the customer key, and the closed-list actions to apply.
type DesiredState struct {
	Environment      string   `json:"environment"`
	ImageDigest      string   `json:"image_digest"`
	Registry         string   `json:"registry"`
	ImageSignature   string   `json:"image_signature"`
	ProjectionHash   string   `json:"projection_hash"`
	ConfigVersion    string   `json:"config_version"`
	PolicyVersion    string   `json:"policy_version"`
	SnapshotVersion  string   `json:"snapshot_version"`
	CompanyState     string   `json:"company_state"`
	ConnectorVersion string   `json:"connector_version,omitempty"`
	Actions          []Action `json:"actions"`
	IssuedAt         int64    `json:"iat"`
}

// PermissionSnapshot is the document Egret signs to say which grants an environment holds, in identifiers alone, with
// its own version and issue time. The connector tracks its sequence number independently of the desired state.
type PermissionSnapshot struct {
	Environment string   `json:"environment"`
	Version     string   `json:"version"`
	Grants      []string `json:"grants"`
	IssuedAt    int64    `json:"iat"`
}
