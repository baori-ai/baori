import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const loop = 'internal/engine/loop/'
const engine = 'internal/engine/'

void test(
  'AC-21: a reduce loop and a list walk that is not an each never run two items at once (acceptance 5)',
  goProof(
    `${loop}TestAcceptance5AReduceNeverRunsInParallelWhateverLanesItIsGiven`,
    `${loop}TestAc21AReduceNeverRunsTwoItemsAtOnceAndThreadsTheCarriedValue`,
    `${engine}TestAc21AReduceRunsOneItemAtATimeAndKeepsTheLastCarriedValue`,
  ),
)
void test(
  'AC-21: an each in lanes gives the result an in-order run gives (the small form of acceptance 4)',
  goProof(
    `${loop}TestAcceptance4AnEachInLanesMatchesTheInOrderResultWhenLanesFinishOutOfOrder`,
    `${loop}TestAc21AnEachInLanesGivesTheResultAnInOrderRunGives`,
  ),
)
void test(
  'AC-22: an each loop on one server with no settings runs at most 4 items at once, and 2 for 2 items',
  goProof(
    `${loop}TestAc22AnEachLoopWithNoSettingsRunsAtMostFourAtOnceAndTwoForTwoItems`,
    `${engine}TestAc22AnEachWithNoSettingsRunsAtMostFourItemsAtOnce`,
  ),
)
void test(
  'AC-19: the guard runs an each over every item and keeps the results in list order',
  goProof(
    `${engine}TestAc19AnEachRunsItsStepsForEveryItemAndKeepsTheResultsInListOrder`,
    `${loop}TestAc19AnEachHostGivesEveryItemsInnerResultsAndPathsUnderTheLoop`,
  ),
)
void test(
  'AC-3: a duplicate item key in the input stops the loop with a named error',
  goProof(
    `${loop}TestAc3ADuplicateItemKeyStopsTheLoopWithANamedError`,
    `${engine}TestAc3ALoopWithADuplicateItemKeyOrAFailedItemFailsTheRun`,
  ),
)
void test(
  'AC-4 AC-1: a two-day loop on the embedded file continues from its last checkpoint after the guard is killed (acceptance 7)',
  goProof(
    'cmd/guard/TestAC4AC1ATwoDayLoopOnTheEmbeddedFileContinuesFromItsLastCheckpointAfterTheGuardIsKilled',
    `${engine}TestAC1AReduceKilledAfterACheckpointContinuesFromItAndNoItemBeforeItRunsTwice`,
  ),
)
void test(
  'AC-2 AC-32: checkpoints are written per batch of 500, after 60 seconds and at the loop end',
  goProof(
    `${engine}TestAC32AC2AnEachOf1200ItemsWritesCheckpointsAt500And1000AndItsEnd`,
    `${loop}TestAC32SlowItemsWriteACheckpointAfterSixtySecondsBeforeFiveHundred`,
  ),
)
void test(
  'AC-33 AC-3: a crash mid-batch in a loop creates no outside record twice (acceptance 6)',
  goProof(
    'cmd/guard/TestAC33AC4ACrashMidBatchInALoopOnTheEmbeddedFileCreatesNoOutsideRecordTwice',
    `${engine}TestAC33AC3ACrashMidBatchInALoopCreatesNoOutsideRecordTwice`,
    `${loop}TestAC3AnActionIDIsTheSameForTheSameRunLoopItemAndStep`,
  ),
)
