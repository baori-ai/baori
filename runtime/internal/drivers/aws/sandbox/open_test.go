//go:build awssandbox && awssandboxopen

package sandbox_test

// No open item is left: A4 (websocket_test.go) and A8 (streaming_test.go) build under awssandbox alone. The file keeps
// the awssandboxopen tag in place for the next item no sandbox run can measure yet.
