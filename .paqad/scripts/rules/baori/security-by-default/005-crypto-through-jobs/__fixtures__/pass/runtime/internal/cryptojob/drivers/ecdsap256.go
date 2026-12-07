package drivers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
)

var Curve = elliptic.P256()

var _ = ecdsa.Verify
