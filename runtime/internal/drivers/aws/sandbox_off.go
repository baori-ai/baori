//go:build !awssandbox

package aws

// sandboxBuild is false in every build but the layer 3 one, so a test run never reaches real AWS.
const sandboxBuild = false
