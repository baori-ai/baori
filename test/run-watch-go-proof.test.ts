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

void test(
  'AC-61: a finish runs only the parked step within the most, and the run stops naming who answered',
  goProof(
    engine('TestAC61AFinishRunsOnlyTheParkedStepAndStopsTheRunNamingWhoAnswered'),
    engine('TestAC61InALoopOnlyTheParkedItemsStepRuns'),
    engine('TestAC61InALoopOfOneStepTheItemsAfterTheParkedOneNeverStart'),
    engine('TestAC61WhenSeveralItemsParkedAtOnceOneFinishes'),
    engine('TestAC61AFinishAtTheMonthBudgetSpendsNoMoreThanTheMostOfTheMonth'),
    engine('TestAC61InAParallelGroupOnlyTheParkedBranchGoesOnAndItsSiblingIsNotCutOff'),
    engine('TestAC61AFinishedStepThatNeedsMoreThanTheMostStopsTheRunAndParksItNoSecondTime'),
    engine('finishing/TestAC61OnlyTheParkedStepAndWhatHoldsItGoOnAndEverythingElseWaitsThenStops'),
    engine('ledger/TestAC61AtMostLiftsALimitAndNeverLowersOrChangesTheOneOnRecord'),
  ),
)

void test(
  'AC-62: a finish of the last step completes the run',
  goProof(engine('TestAC62AFinishOfTheLastStepCompletesTheRun')),
)

void test(
  'AC-63: a finish whose worst case is above the most is refused and the run stays parked',
  goProof(
    engine('TestAC63AFinishWhoseWorstCaseIsAboveTheMostIsRefusedAndTheRunStaysParked'),
    engine('ledger/TestAC63AFinishIsHeldAgainstTheMostOfTheRunAndOfTheMonth'),
  ),
)

void test(
  'AC-64: a run whose guard dies while the finished step runs still ends after that step',
  goProof(
    engine('TestAC64ARunWhoseGuardDiesWhileTheFinishedStepRunsStillEndsAfterThatStep'),
    engine('TestAC64APromiseSavedJustBeforeTheGuardDiedIsKeptThoughTheStepStillReadsParked'),
  ),
)

void test(
  'AC-65: of two budget answers one wins, a body with none or two is refused, and so is a person without the right',
  goProof(
    'internal/server/TestAC65OfTwoBudgetAnswersAtOnceOneWinsAndTheOtherIsToldTheRunMovedOn',
    'internal/server/TestAC65ABudgetAnswerIsOneOfRaiseFinishAndStop',
    'internal/server/TestAC65AFinishWithNoRoomForTheStepIsRefusedWithTheRuleAlone',
    'internal/server/TestAC65APersonWithoutTheRightCannotAnswerABudget',
  ),
)

void test(
  'AC-66: ten items at two cents with ninety left is 1.80 resting on ten, and what nobody knows is unknown, never zero',
  goProof(
    engine('ledger/TestAC66TenItemsAtTwoCentsWithNinetyLeftIsOneEightyRestingOnTen'),
    engine('ledger/TestAC66AnEstimateNobodyKnowsIsTheWordUnknownWithItsReasonAndNeverZero'),
    engine('loop/TestAC66EveryPageIsAskedItsLanesWithTheItemsLeftAndALastPageAlwaysKnowsThem'),
    engine('TestAC66ARunParkedInALoopSaysWhatTheItemsLeftWouldCostAndOnHowManyItemsThatRests'),
    engine('TestAC66ARunParkedOnTheFirstItemOrOutsideALoopSaysWhatIsKnown'),
  ),
)

void test(
  'AC-67: every place that parks a run carries a closed code beside its sentence',
  goProof(engine('TestAC67EveryPlaceThatParksARunCarriesAClosedCodeBesideItsSentence')),
)

void test(
  'AC-63: an answer at the month budget is refused while the month cannot be read, and the run stays parked',
  goProof('internal/engine/atbudget/TestAC63AnAnswerIsRefusedWhileTheMonthCannotBeRead'),
)
