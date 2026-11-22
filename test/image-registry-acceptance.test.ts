import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const pinned = 'cmd/guard/TestTheRegistrySigningProofIsPinned'

// @obligation AC-16
void test(
  'AC-16: an image pushed to the local registry is signed and verified by digest, and imagesig accepts its payload',
  goProof(pinned, 'internal/imagesig/TestVerifyCosignFixtures'),
)

// @obligation AC-17
void test(
  'AC-17: an unsigned image, a tampered digest, a tag-only reference and a wrong key are each refused',
  goProof(pinned, 'internal/imagesig/TestCheckImageIsTheOneDeployCheck'),
)

// @obligation AC-19
void test(
  "AC-19: drivertest's signer emits the production simple-signing payload and imagesig verifies it",
  goProof('internal/drivers/drivertest/TestSignerEmitsTheProductionFormat'),
)

// @obligation AC-21
void test('AC: the registry proof runs under dockerproofs', goProof(pinned))
