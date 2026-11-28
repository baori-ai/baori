// waitFor deadlines in the guard (ruling OQ-B of change 01M8HT3D7RWRDKE506V8H6E9JV, which cites OQ12 and Q6, and
// ruling OQ-J): a parked waitFor keeps its deadline and arms one keyed wait-deadline wake, the deadline ends the step
// by its otherwise once, a late targeted event is refused 410 or 409, and a race ends the step through one
// store.ClaimUnique write, proven by the Go tests named below.
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = 'internal/engine/'
const server = 'internal/server/'

// @obligation SV-61
// @obligation AC-35
void test(
  'AC-35: a parked waitFor keeps its deadline as an additive field and arms one keyed wake, and no sweep ends it',
  goProof(
    `${engine}TestAC35AParkedWaitForKeepsItsDeadlineAndArmsOneKeyedWakeAndNoSweepEndsIt`,
    `${engine}TestAC35AWaitForParkedBeforeDeadlinesKeepsNoneAndNeverExpires`,
  ),
)

// @obligation SV-62
// @obligation AC-36
void test(
  'AC-36: at the deadline a waitFor ends by stop, continue or hand over exactly once, on Lambda and on a server',
  goProof(
    `${engine}TestAC36AtTheDeadlineALambdaWaitForEndsByItsOtherwiseOnce`,
    `${engine}TestAC36AtTheDeadlineAServerWaitForEndsByItsOtherwiseOnce`,
    `${engine}TestAServerThatRestartsTimesItsParkedDeadlinesAgainAndEndsTheStepOnce`,
  ),
)

// @obligation SV-62
// @obligation AC-37
void test(
  'AC-37: a deadline wake that fires late is asserted within the stated tolerance, never at an exact time',
  goProof(`${engine}TestAC37ADeadlineWakeThatFiresLateEndsTheStepWithinTheTolerance`),
)

// @obligation SV-63
// @obligation AC-38
void test(
  'AC-38: a late targeted event is refused 410 or 409 under the caller check, changes nothing and is never held',
  goProof(
    `${engine}TestAC38ALateTargetedEventIsRefusedAndNeverHeld`,
    `${server}TestAC38ATargetedEventAfterTheDeadlineIsRefusedGoneAndChangesNothing`,
    `${server}TestAC38ATargetedEventAfterAnotherSettledTheStepIsRefusedConflictAndChangesNothing`,
    `${server}TestAC38ALateEventFromACallerWhoMayNotReachTheRunIsRefusedAsToday`,
    `${server}TestAC38AnUntargetedEventAfterTheDeadlineIsTakenByNone`,
  ),
)

// @obligation SV-64
// @obligation AC-39
void test(
  'AC-39: an arrival racing the deadline ends the step exactly once through one store.ClaimUnique write',
  goProof(
    `${engine}TestAC39ADeadlineThatWinsTheRaceEndsTheStepOnceAndTheArrivalIsRefusedAsExpired`,
    `${engine}TestAC39AnArrivalThatWinsTheRaceEndsTheStepOnceAndTheDeadlineChangesNothing`,
    `${engine}TestAC39ADeadlineAndAnArrivalWritingAtOnceEndTheStepExactlyOnceEveryTime`,
  ),
)
