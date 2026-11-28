package driver

// PlacedPolicy builds the scoped policy over the given actions instead of Needed(), so a test can hand it a right no
// statement places.
func PlacedPolicy(actions []string, account, repositoryARN, deployerARN string) (string, error) {
	return scopedPolicy(actions, account, repositoryARN, deployerARN)
}

// RolePolicies gives the inline policies of the runtime and scheduler roles in the account and region, so a test can
// prove the boundary allows every action they hold.
func RolePolicies(account, region string) []string {
	where := place{account: account, region: region}
	return []string{runtimePolicy(where), schedulerPolicy(where)}
}
