package storetest

import "os"

// osGetenv reads the environment, and getenv is what Open reads, which a test of this package replaces.
var (
	osGetenv = os.Getenv
	getenv   = osGetenv
)
