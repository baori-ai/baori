// @obligation AC-39
// @obligation LW-17
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/egret/engine/${name}`

void test(
  'AC-39: PushImage gives the pushed manifest digest and sends the auth in X-Registry-Auth',
  goProof(engine('TestAC39PushImageGivesThePushedManifestDigest')),
)

void test(
  'AC-39: PushImage reads the digest from the status line',
  goProof(engine('TestAC39PushImageReadsTheDigestFromTheStatusLine')),
)

void test(
  'AC-39: an error line in the push stream fails the push',
  goProof(engine('TestAC39AnErrorLineInThePushStreamFails')),
)

void test(
  'AC-39: a push stream naming no digest fails',
  goProof(engine('TestAC39APushWithNoDigestFails')),
)

void test(
  'AC-39: the registry auth never prints its password',
  goProof(engine('TestAC39TheRegistryAuthNeverPrintsItsPassword')),
)

void test(
  'AC-39: Layers gives the image RootFS.Layers',
  goProof(engine('TestAC39LayersGivesRootFSLayers')),
)
