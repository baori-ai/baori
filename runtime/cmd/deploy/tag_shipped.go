//go:build !deploytest

package main

// deployTestTag is false in a shipped build: the test-only pin and key files are ignored.
const deployTestTag = false
