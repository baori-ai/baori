//go:build deploytest

package main

// deployTestTag is true in a binary built with the deploytest tag: it reads the test-only pin and key files.
const deployTestTag = true
