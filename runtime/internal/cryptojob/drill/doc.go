// Package drill is the swap drill (FR-33, #115): a test-only swap-drill driver, built only with the swapdrill build
// tag, that is swapped into each job of a copy of the crypto suite one after another and back. Before each switch it
// seals, signs or computes sample data under the original driver; under the switch that data must still open or
// verify through the suite's stillAccepted entry, and after switching back it must still open or verify while the
// drill's own data is refused. A release build never carries this package or its driver (AC-57).
//
// The driver wraps Go's crypto packages only: sealing is AES-256-GCM under cipher id 0xFE (the FR-47 table's
// test-only id), signing is Ed25519, mac and keyedDigest are HMAC-SHA512, kdf is HKDF-SHA512 and digest is SHA-512.
// One driver serves every job, because it implements every driver kind under the one name swap-drill.
//
// This file has no build tag, so a build without swapdrill sees an empty package and never the driver.
package drill
