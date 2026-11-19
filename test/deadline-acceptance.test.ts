import { test } from 'node:test'

import { goProofsBy } from './go-proofs/proof-tests.js'

const engine = 'internal/engine/'
const store = 'internal/store/'

const proved = goProofsBy({
  'AC-11': `${engine}TestTD01M7QCASWN89DSES1BGXBVFCCGAC11APassedTicketDeadlineFailsTheStepAndTheTicketStaysRefused`,
  'AC-14': [
    `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
    `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`,
  ],
  'AC-15': `${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`,
  'AC-16': `${engine}TestAC16AnAnswerOnTheFirstTicketAfterTheRetryIsRefusedAndOnlyTheSecondResumes`,
  'AC-17': `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
  'AC-19': `${engine}TestAC19TheFailureOfAnExpiredStepNamesTheCodeStepAttemptAndDeadlineButNoToken`,
  'AC-21': `${store}TestAC21ARunWithADeadlineIsReadAndWrittenByThePreviousRelease`,
  'AC-22': `${engine}TestAC22APlanCompiledBeforeB4SendsNoSecondReminder`,
  'AC-23': `${store}TestAC23TicketExpiredIsARunErrorCodeTheCatalogDescribes`,
  'AC-27': [
    `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
    `${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`,
    `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares/no_handling_fails_the_run_with_ticket_expired_and_alerts`,
  ],
  'AC-28': `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`,
  'AC-29': `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
})

// Acceptance test 3 of section 11.4: a deadline passes on a lost answer, and the run retries, asks or fails as its line
// declares. Every proof runs on the fake clock.

void test(
  'AC-11: a passed ticket deadline fails the waiting step and a later post to the ticket is refused as expired',
  proved('AC-11'),
)
void test(
  'AC-14: a lost answer leaves its slow step by each exit its line declares',
  proved('AC-14'),
)
void test(
  'AC-15: two lost answers on a .tries(2) line fail the run with ticket_expired and open no third ticket',
  proved('AC-15'),
)
void test(
  'AC-16: an answer on the first ticket after a retry is refused and only the second ticket resumes the step',
  proved('AC-16'),
)
void test(
  'AC-17: a slow write retried after its deadline carries the same operation id and idempotency key',
  proved('AC-17'),
)
void test(
  'AC-19: the failure of an expired step names the code, step, attempt and deadline but no ticket token',
  proved('AC-19'),
)
void test(
  'AC-21: a run with a deadline is read and written by the previous release',
  proved('AC-21'),
)
void test(
  'AC-22: a plan compiled before this change loads and its approval sends no second reminder',
  proved('AC-22'),
)
void test(
  'AC-23: ticket_expired is a run error code the guard and the error catalog agree on',
  proved('AC-23'),
)
void test(
  'AC-27: test 3 of section 11.4, a lost answer on .tries(n) retries with a fresh deadline and with no handling fails',
  proved('AC-27'),
)
void test(
  'AC-28: a lost answer never leaves its run waiting once the deadline passed and the sweep ran',
  proved('AC-28'),
)
void test(
  'AC-29: a provider that already did the write under the key returns the first result and records one write',
  proved('AC-29'),
)
