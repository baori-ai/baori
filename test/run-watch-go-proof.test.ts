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

void test(
  'AC-59: a 429 halves the lanes of the next page, clean pages add them back, and the results are those of one lane',
  goProof(
    slices('TestAC59A429HalvesTheLanesOfTheNextPageAndEachCleanPageAddsOneBackUpToTheDial'),
    engine(
      'TestAC59A429OnPageOneGivesTwoThreeAndFourLanesAndTheResultsAndCheckpointsOfAOneLaneRun',
    ),
    'internal/connector/TestAC59A429OfAToolCallIsToldToTheLoopItIsMadeInEvenWhenARetrySucceeds',
    'internal/models/TestAC59A429OfAModelCallIsToldToTheLoopItIsMadeIn',
  ),
)

void test(
  'AC-60: a short store pool lowers the lanes to no less than one, and a store with no pool changes nothing',
  goProof(
    slices(
      'TestAC60AStorePoolWithFewerFreeConnectionsThanLanesLowersThemAndAStoreWithNoPoolChangesNothing',
    ),
    engine('TestAC60AShortStorePoolLowersTheLanesOfTheNextPageAndNoPoolLeavesThem'),
    'internal/store/postgres/TestAC60TheStoreSaysHowManyConnectionsItsPoolHasFreeAndAPoolWithNoLimitSaysNothing',
    'cmd/guard/TestAC60OnlyAStoreWithAPoolOfItsOwnSaysHowMuchIsFree',
  ),
)
