// Package sandbox holds the layer 3 tests of the AWS driver: each measures one real-AWS number docs/drivers/aws.md
// lists as an open item. The tests build only under the awssandbox tag, which CI never sets, and fail unless a sandbox
// account is configured. The package itself holds the A4 WebSocket probes (IdleTime, Lifetime and LargestFrame),
// which the sandbox test runs against real API Gateway and the layer 2 Docker proof runs against the AWS emulator.
package sandbox
