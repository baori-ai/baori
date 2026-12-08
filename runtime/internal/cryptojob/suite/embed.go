package suite

import (
	// The blank import compiles the shipped suite and vendor list into the binary.
	_ "embed"
)

// The copies are byte copies of packages/contract/crypto, made by go generate, because the embed directive cannot
// reach outside this module. TestAC5EmbeddedCopiesEqualTheShippedFiles fails when a copy drifts.
//
//go:generate cp ../../../../packages/contract/crypto/crypto-suite.json ../../../../packages/contract/crypto/vendor-schemes.json .

//go:embed crypto-suite.json
var suiteFile []byte

//go:embed vendor-schemes.json
var vendorFile []byte
