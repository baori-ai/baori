import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const slices = (name: string): string => `internal/engine/slice/${name}`
const engine = (name: string): string => `internal/engine/${name}`

void test(
  'AC-53: each place that parks a run names a closed reason and a sentence',
  goProof(
    engine('TestAC53EachPlaceThatParksARunPassesTheContractCheck'),
    engine('TestAC53TheGuardRefusesAParkWithNoCodeItKnowsOrNoSentence'),
  ),
)

void test(
  'AC-56: every dial is used in its bounds and refused by name past them, by serve and by wake',
  goProof(
    slices('TestAC56EachDialIsUsedInItsBoundsAndRefusedByNamePastThem'),
    slices('TestAC56AnUnknownFieldAWrongTypeAndABrokenFileAreRefusedByName'),
    'cmd/guard/TestAC56ServeAndWakeRefuseToStartOnADialOutOfBoundsNamingIt',
  ),
)

void test(
  'AC-57: no file gives sixty seconds and four lanes, and serve and wake use and log one file',
  goProof(
    slices('TestAC57NoFileGivesSixtySecondsAndFourLanes'),
    'cmd/guard/TestAC57ServeAndWakeLogTheSameDialsAndTheDefaultWithNoFile',
    'cmd/bootstrap/TestAC57ServeAndWakeReadTheOneSlicePolicyOfTheImage',
  ),
)
