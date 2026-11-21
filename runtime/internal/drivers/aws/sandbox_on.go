//go:build awssandbox

package aws

// sandboxBuild is true only in the layer 3 build, which CI never makes: its tests reach a real sandbox account.
const sandboxBuild = true
