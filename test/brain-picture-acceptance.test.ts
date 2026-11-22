import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const picture = (name: string): string => `internal/brain/picture/${name}`
const rules = (name: string): string => `internal/brain/rules/${name}`

// @obligation AC-90
void test(
  'AC-90: a signup filed from Stripe and the same email from HubSpot make one thing with both keys',
  goProof(
    picture('TestTwoToolsFileOneThing'),
    'internal/store/sqlstore/picturetable/TestThePictureTablesPassTheOnePictureSuite',
  ),
)

// @obligation AC-91
void test(
  'AC-91: two matching things are linked and flagged for a person, never joined',
  goProof(picture('TestTwoMatchingThingsAreLinkedAndFlaggedNeverJoined')),
)

// @obligation AC-92
void test(
  'AC-92: a source event delivered in two batches is filed once',
  goProof(picture('TestAHappeningIsFiledOnce')),
)

// @obligation AC-93
void test(
  'AC-93: since moves only when the holder changes',
  goProof(picture('TestSinceMovesOnlyWithTheHolder')),
)

// @obligation AC-94
void test(
  'AC-94: a held thing is flagged stuck once at exactly its stuck age on the engine clock',
  goProof(
    rules('TestStuckBoundaryAndFlagOnce'),
    rules('TestAThingIsFlaggedAgainOnlyAfterItsHolderChanges'),
  ),
)

// @obligation AC-95
void test(
  'AC-95: a happening no agent handles is counted once and nothing crossing to Egret carries content',
  goProof(
    rules('TestAHappeningWithNoAgentIsCountedOnce'),
    rules('TestNothingCrossingToEgretCarriesBusinessContent'),
  ),
)

// @obligation AC-96
void test(
  'AC-96: personal keys are keyed digests under a per-tenant key sealed with the memory key',
  goProof(
    picture('TestPersonalKeysAreKeyedDigests'),
    picture('TestTheTenantKeyIsSealedApartAndStable'),
  ),
)

// @obligation AC-97
void test(
  'AC-97: happenings and their touches follow the run retention sweep and things stay',
  goProof(picture('TestHappeningsFollowTheRunRetention')),
)

// @obligation AC-98
void test(
  'AC-98: a signed input delivery is queued without a run and a forged one is refused',
  goProof('internal/brain/inputs/TestInputsQueueWithoutARun'),
)

// @obligation AC-99
void test(
  'AC-99: the picture tools sit on the baori connection, intake alone writes',
  goProof(
    'internal/brain/tools/TestPictureToolsOnTheBuiltInConnection',
    'internal/brain/tools/TestIntakeFilesAndWatchReadsThroughTheTools',
    'cmd/guard/phasehwire/TestPictureToolsOnceWired',
  ),
)
