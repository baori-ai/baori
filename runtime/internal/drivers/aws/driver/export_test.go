package driver

// PlacedPolicy builds the scoped policy over the given actions instead of Needed(), so a test can hand it a right no
// statement places.
func PlacedPolicy(actions []string, account, repositoryARN, deployerARN string) (string, error) {
	return scopedPolicy(actions, account, repositoryARN, deployerARN)
}
