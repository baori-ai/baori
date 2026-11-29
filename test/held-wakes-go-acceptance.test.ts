// Held wakes in the run database (chief ruling OQ-N (a)) and the job-driven run behind drivers/jobrun (OQ-O (c)),
// proven by the Go tests named below.
// @obligation SV-95
// @obligation SV-96
// @obligation AC-56
// @obligation AC-57
// @obligation AC-58
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const held = 'internal/wakes/held/'
const table = 'internal/store/sqlstore/heldtable/'
const jobrun = 'internal/drivers/jobrun/'

// @obligation SV-95
// @obligation AC-56
void test(
  'AC-56: held wakes are unique by name, a tick reads bounded batches by the due index, fires each once and deletes it',
  goProof(
    `${table}TestAC56ArmingANameAgainReplacesItsOneRow`,
    `${table}TestAC56CancellingANameDeletesItsRowAndAMissingNameCountsAsCancelled`,
    `${table}TestAC56AClaimDeletesOneBoundedBatchOfDueRowsOldestFirst`,
    `${table}TestAC56TheDueTimeReadOfAClaimGoesThroughTheDueIndex`,
    `${table}TestAC56AClaimedRepeatingRowIsHeldAgainAtItsNextTimeInTheSameWrite`,
    `${held}TestAC56AWakeArmedTwiceUnderOneNameFiresOnceAtItsLastTime`,
    `${held}TestAC56ACancelledWakeNeverFires`,
    `${held}TestAC56ARepeatingWakeFiresAtEachCadenceTimeOnce`,
    `${held}TestAC56ATickReadsBoundedBatchesAndLeavesTheRestToTheNextTick`,
  ),
)

// @obligation SV-95
// @obligation AC-57
void test(
  'AC-57: the held wakes steps add only their table, the way down drops only it, and a server store never holds it',
  goProof(
    `${table}TestAC57TheStepsOnlyAddTheHeldTableAndTheWayDownDropsOnlyIt`,
    `${table}TestAC57ThePostgresDialectSkipsRowsAnotherClaimHolds`,
    `${held}TestAC57AFreshEmbeddedStoreHoldsNoHeldWakesUntilACloudInstallAsks`,
  ),
)

// @obligation SV-96
// @obligation AC-58
void test(
  'AC-58: two ticks forced together by a barrier never fire one wake twice',
  goProof(`${held}TestAC58TwoTicksForcedTogetherNeverFireOneWakeTwice`),
)

void test(
  'a job execution splits by its timeout and a stop signal saves the run and arms one continue wake',
  goProof(
    `${jobrun}TestAnExecutionSplitsBeforeAStepOnlyWhenLessThanLowTimeIsLeft`,
    `${jobrun}TestAStopSignalSavesTheRunAndArmsExactlyOneContinueWake`,
    `${jobrun}TestTheDueJobRunsGuardWakeDueEachMinute`,
  ),
)
