// Package release names the two settings a guard on AWS Lambda reads which release it is from, so the driver that
// writes the one and the guard that reads both agree.
package release

const (
	// DigestSetting is the digest of the release a version of the function was published for. The deploy writes it into
	// the function's settings before it publishes the version, so each version keeps its own.
	DigestSetting = "BAORI_RELEASE_DIGEST"
	// VersionSetting is the published version of the function an invocation runs, which Lambda sets.
	VersionSetting = "AWS_LAMBDA_FUNCTION_VERSION"
)
