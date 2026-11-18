import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = 'internal/engine/'
const store = 'internal/store/'

// Acceptance test 3 of section 11.4: a deadline passes on a lost answer, and the run retries, asks or fails as its line
// declares. Every proof runs on the fake clock.

void test(
  'AC-11: a passed ticket deadline fails the waiting step and a later post to the ticket is refused as expired',
  goProof(
    `${engine}TestTD01M7QCASWN89DSES1BGXBVFCCGAC11APassedTicketDeadlineFailsTheStepAndTheTicketStaysRefused`,
  ),
)

void test(
  'AC-14: a lost answer leaves its slow step by each exit its line declares',
  goProof(
    `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
    `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`,
  ),
)

void test(
  'AC-15: two lost answers on a .tries(2) line fail the run with ticket_expired and open no third ticket',
  goProof(`${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`),
)

void test(
  'AC-16: an answer on the first ticket after a retry is refused and only the second ticket resumes the step',
  goProof(`${engine}TestAC16AnAnswerOnTheFirstTicketAfterTheRetryIsRefusedAndOnlyTheSecondResumes`),
)

void test(
  'AC-17: a slow write retried after its deadline carries the same operation id and idempotency key',
  goProof(
    `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
  ),
)

void test(
  'AC-19: the failure of an expired step names the code, step, attempt and deadline but no ticket token',
  goProof(`${engine}TestAC19TheFailureOfAnExpiredStepNamesTheCodeStepAttemptAndDeadlineButNoToken`),
)

void test(
  'AC-21: a run with a deadline is read and written by the previous release',
  goProof(`${store}TestAC21ARunWithADeadlineIsReadAndWrittenByThePreviousRelease`),
)

void test(
  'AC-22: a plan compiled before this change loads and its approval sends no second reminder',
  goProof(`${engine}TestAC22APlanCompiledBeforeB4SendsNoSecondReminder`),
)

void test(
  'AC-23: ticket_expired is a run error code the guard and the error catalog agree on',
  goProof(`${store}TestAC23TicketExpiredIsARunErrorCodeTheCatalogDescribes`),
)

void test(
  'AC-27: test 3 of section 11.4, a lost answer on .tries(n) retries with a fresh deadline and with no handling fails',
  goProof(
    `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
    `${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`,
    `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares/no_handling_fails_the_run_with_ticket_expired_and_alerts`,
  ),
)

void test(
  'AC-28: a lost answer never leaves its run waiting once the deadline passed and the sweep ran',
  goProof(`${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`),
)

void test(
  'AC-29: a provider that already did the write under the key returns the first result and records one write',
  goProof(
    `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
  ),
)
