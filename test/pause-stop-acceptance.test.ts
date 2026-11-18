import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const controls = 'internal/controls/'
const control = 'internal/engine/control/'
const engine = 'internal/engine/'
const server = 'internal/server/'
const tickets = 'internal/tickets/'
const suite = 'internal/store/conformance/controls/'
const memory = 'internal/store/memory/'
const embedded = 'internal/store/embedded/'
const table = 'internal/store/sqlstore/controltable/'

const queued = `${engine}TestAC1ANewRunUnderPauseIsQueuedForLaterAndStartsOnceOnUnpause`
const refused = `${engine}TestAC6AC11ANewRunUnderStopIsRefusedAndUnderEmergencyStopBeforeItsChecks`
const doors = `${server}TestAC1AC6ANewRunIsQueuedUnderPauseAndRefusedWith503UnderStop`
const schedules = `${server}TestAC4AC9AC34AScheduleTimeIsSkippedUnderPauseAndStartsNothingUnderStop`
const answers = `${tickets}TestAC10AC15AC33ATicketIsRefusedUnderStopHeldUnderEmergencyStopAndAcceptedUnderPause`
const parked = `${engine}TestAC8AC13ARunParkedOnAnApprovalIsCancelledByStopAndHeldByEmergencyStop`
const held = `${engine}TestAC12AC30UnderEmergencyStopARunningRunIsHeldAndOnReleaseGoesOn`
const moves = `${controls}TestAC20AC21OnlyTheAllowedMovesApplyAndEveryOtherIsRefusedAndRecorded`
const cells = `${controls}TestINV1EveryCellOfTheB7TableHasItsOutcome`

void test(
  'AC-1: a new run under Pause is queued for later and starts once on Unpause',
  goProof(queued, doors),
)
void test(
  'AC-2 AC-3: under Pause running work finishes and parked runs keep waiting',
  goProof(
    cells,
    `${control}TestFR20FR22FR24StopAndEmergencyStopReachEveryWaitingParkedAndQueuedRun`,
  ),
)
void test(
  'AC-4: a schedule time under Pause is recorded as skipped with reason paused',
  goProof(schedules),
)
void test('AC-5: a ticket answer under Pause is accepted and kept', goProof(answers))
void test(
  'AC-6: a new run under Stop answers 503 with one sentence and stores nothing',
  goProof(doors, refused),
)
void test(
  'AC-7: a step running under Stop finishes once and the run ends stopped',
  goProof(
    `${engine}TestAC7UnderStopAStepRunningFinishesOnceAndTheRunEndsStoppedAtItsNextCheckpoint`,
  ),
)
void test('AC-8: parked runs are cancelled by Stop with a reason', goProof(parked))
void test('AC-9 AC-14 AC-34: under Stop and Emergency stop schedules are off', goProof(schedules))
void test('AC-10 AC-33: a ticket under Stop is refused 410 with no token', goProof(answers))
void test(
  'AC-11: Emergency stop refuses a new run before its plan and input checks',
  goProof(refused),
)
void test(
  'AC-12: a step running under Emergency stop finishes once and the run is held',
  goProof(held),
)
void test('AC-13: held runs stay held when their deadlines pass', goProof(parked))
void test('AC-15: a ticket under Emergency stop is held, not delivered', goProof(answers))
void test(
  'AC-16: every cell of the B7 table behaves as ruled',
  goProof(cells, queued, refused, held, parked),
)
void test(
  'AC-17 AC-18 AC-36: only the operator applies a control or reads the records, and every attempt is recorded',
  goProof(`${controls}TestAC18AC36AKeyWithoutOperatorIsRefusedRecordedAndSeesOnlyTheState`),
)
void test('AC-20 AC-21: only the allowed moves apply', goProof(moves))
void test(
  'AC-22: of two operators from one read only one applies',
  goProof(`${controls}TestAC22OfTwoOperatorsFromOneReadOnlyOneApplies`),
)
void test(
  'AC-23: runs queued for later follow the stronger control',
  goProof(`${engine}TestAC23RunsQueuedForLaterFollowTheParkedRunsOfTheStrongerControl`),
)
void test(
  'AC-26 AC-27: every store obeys one control state and refuses a stale write',
  goProof(
    `${memory}TestAC26ControlsConformanceOnTheMemoryStore`,
    `${embedded}TestAC26ControlsConformanceOnTheEmbeddedStore`,
    `${suite}TestAC27ControlsConformanceRunsOnOneHandle`,
  ),
)
void test(
  'AC-28: a control the store did not take is not in force',
  goProof(
    `${controls}TestAC28AControlTheStoreDidNotTakeIsNotInForceAndAffectsNoRun`,
    `${table}TestAC28AControlOnABrokenDatabaseIsNotInForce`,
  ),
)
void test('AC-30: a released run goes on and a cancelled one ends stopped', goProof(held, parked))
void test(
  'AC-35: a reason is plain text of at most 500 characters',
  goProof(`${controls}TestAC35AReasonIsPlainTextOfAtMost500CharactersAndMayBeLeftOut`),
)
void test(
  'AC-43: the step down of version 10 is refused while a control is in force',
  goProof(`${table}TestAC43TheStepDownIsRefusedUnderAControlOrWithHeldOrQueuedRuns`),
)
