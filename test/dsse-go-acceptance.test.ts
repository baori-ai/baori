import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const dsse = (name: string): string => `internal/dsse/${name}`
const keyless = (name: string): string => `internal/dsse/keyless/${name}`
const egret = (name: string): string => `internal/egret/${name}`

// @obligation AC-16
void test(
  'AC-16: the Go payload types, refusal codes and schemes equal the enums of common.json',
  goProof(
    dsse('TestPayloadTypesEqualCommonJSON'),
    dsse('TestRefusalCodesEqualCommonJSON'),
    dsse('TestSchemesEqualCommonJSON'),
  ),
)

// @obligation AC-20
void test(
  'AC-20: a P-256 envelope verifies in Go with ASN.1 and P1363 signatures, Go-signed and TS-signed',
  goProof(dsse('TestP256Verifies')),
)

// @obligation AC-21
void test(
  'AC-21: RSA-2048 envelopes verify in Go under their declared PKCS1 v1.5 and PSS schemes',
  goProof(dsse('TestRSA2048Verifies')),
)

// @obligation AC-22
void test(
  'AC-22: the recorded keyless bundle verifies in Go against the shipped root with the network blocked',
  goProof(keyless('TestKeylessVerifiesOffline')),
)

// @obligation AC-23
void test(
  'AC-23: an envelope signed by a key outside the key set is refused in Go with wrong-key',
  goProof(dsse('TestAC23AKeyOutsideTheSetIsWrongKey')),
)

// @obligation AC-24
void test(
  'AC-24: one changed payload byte is refused in Go with changed-bytes',
  goProof(dsse('TestAC24OneChangedPayloadByteIsChangedBytes'), keyless('TestKeylessRefusesByName')),
)

// @obligation AC-25
void test(
  'AC-25: a wrong payload type over a payload that is not JSON is refused in Go with wrong-payload-type and no bytes',
  goProof(
    dsse('TestAC25WrongPayloadTypeIsCheckedBeforeTheParse'),
    keyless('TestKeylessRefusesByName'),
  ),
)

// @obligation AC-26
void test(
  'AC-26: in Go a keyless bundle verifies at exactly expires_at and is trusted-root-expired one second after',
  goProof(keyless('TestRootExpiryBoundary')),
)

// @obligation AC-27
void test(
  'AC-27: in Go the trusted root only moves forward and an accepted serial is never reset to the shipped root',
  goProof(keyless('TestRootOnlyMovesForward')),
)

// @obligation AC-27
void test(
  'AC-27: in Go a saved trusted root that no longer reads fails closed and never falls back to the shipped root',
  goProof(egret('TestUnreadableSavedRootFailsClosed')),
)

// @obligation AC-28
void test(
  'AC-28: in Go a keyless identity matches only exactly, with Fulcio 1.15 and 1.17 pinned',
  goProof(keyless('TestIdentityIsExact')),
)

// @obligation AC-29
void test(
  'AC-29: in Go only P-256 and RSA of at least 2048 bits fitting their scheme enter a key set',
  goProof(dsse('TestKeyBoundaries'), dsse('TestNewKeySetRefusesKeysThatDoNotFitTheirScheme')),
)

// @obligation AC-30
void test(
  'AC-30: in Go the key entry pins the scheme and nothing in the envelope can choose it',
  goProof(dsse('TestTheKeyEntryPinsTheScheme')),
)

// @obligation AC-31
void test(
  'AC-31: in Go malformed inputs are malformed-envelope and a compact JWS is jws-refused',
  goProof(dsse('TestAC31MalformedAndJWSAreRefusedByName')),
)

// @obligation AC-32
void test(
  'AC-32: every refusal code of common.json has a case in the signing kit',
  goProof(dsse('TestEveryCodeHasAKitCase')),
)

// @obligation AC-33
void test(
  'AC-33: Go gives the verdict and refusal code the signing kit expects for every case',
  goProof(dsse('TestTSKitVerifiesInGo'), keyless('TestTSKitKeylessCasesVerifyInGo')),
)

// @obligation AC-35
void test(
  'AC-35: a Go refusal sentence leaks nothing and its audit line holds code, document type, keyid and time',
  goProof(dsse('TestRefusalAuditLine')),
)

// @obligation AC-36
void test(
  'AC-36: sigstore-go is imported only under runtime/internal/dsse/keyless',
  goProof(dsse('TestImportBoundaries'), dsse('TestGoModRequiresOnlyTheAllowedModules')),
)

// @obligation AC-37
void test(
  'AC-37: sigstore-go is an exact pin and the Go trusted root is the byte copy of the contract root',
  goProof(keyless('TestShippedRootIsTheCopy'), keyless('TestSigstoreGoIsAnExactPin')),
)

// @obligation AC-40
void test(
  'AC-40: imagesig reads its key through the dsse key set, keeps every cosign verdict, and parses no key of its own',
  goProof('internal/imagesig/TestVerifyCosignFixtures', 'internal/imagesig/TestKeysComeFromDSSE'),
)
