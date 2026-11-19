import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const engine = 'internal/engine/'
const early = 'internal/engine/earlyevent/'
const tickets = 'internal/tickets/'
const onMemory = 'internal/store/memory/TestAC121ClaimsConformanceOnTheMemoryStore'
const onFile = 'internal/store/embedded/TestAC121ClaimsConformanceOnTheEmbeddedStore'
const onPostgres = 'internal/store/postgres/TestAC121ClaimsConformanceOnPostgres'

void test(
  'AC-13: a webhook replayed after its de-duplication entry expired is applied at most once',
  goProof(`${tickets}TestAC13AReplayAfterTheDeDuplicationEntryExpiredIsAppliedAtMostOnce`),
)
void test(
  'AC-17: an answer before the park is applied once after it, and one for an unknown step is refused',
  goProof(
    `${engine}TestAC118AnAnswerPostedBeforeTheParkIsHeldAndAppliedOnceAfterIt`,
    `${engine}TestAC25AC17ATicketNamingAStepOfAnotherRunOrNoRunIsRefusedAndNeverHeld`,
  ),
)
void test(
  'AC-21: an early answer is accepted at once and the status card then shows the run resumed',
  goProof(`${engine}TestAC21AnEarlyAnswerIsAcceptedAtOnceAndTheCardShowsTheRunResumed`),
)
void test(
  'AC-22: an event addressed to one run before its step parks is taken once, a broadcast is not held',
  goProof(
    `${engine}TestAC22AnEventAddressedToARunBeforeItsStepParksIsTakenOnceWhenItParks`,
    `${engine}TestAC22ABroadcastEventWithNoStepWaitingIsNotHeld`,
  ),
)
void test(
  'AC-23: the held early events of an ended run are removed in fixed batches',
  optInProof(onMemory, onFile, onPostgres),
)
void test(
  'AC-24: a ninth distinct early answer is refused retry later and logged, a repeat is not counted',
  goProof(
    `${engine}TestAC24ANinthDistinctEarlyEventIsRefusedRetryLaterAndARepeatIsNotCounted`,
    `${early}TestAC24AFullStepRefusesTheEarlyEventAndLogsTheStepTheSenderAndTheReason`,
    `internal/server/TestAC24ANinthDistinctEarlyEventForARunIsAnsweredRetryLater`,
    onMemory,
    onFile,
  ),
)
void test(
  'AC-25: a ticket naming a step of another run or no run is refused and never held',
  goProof(`${engine}TestAC25AC17ATicketNamingAStepOfAnotherRunOrNoRunIsRefusedAndNeverHeld`),
)
void test(
  'AC-26: an answer of the wrong shape is refused and never applied',
  goProof(`${engine}TestAC26AnAnswerOfTheWrongShapeIsRefusedAndNeverApplied`),
)
void test(
  'AC-27: an answer early and late lands on one key, marked delivered in the write that resumes the step',
  goProof(
    `${engine}TestAC27AnAnswerEarlyAndLateLandsOnOneKeyMarkedDeliveredWhenTheStepResumes`,
    onMemory,
    onFile,
  ),
)
