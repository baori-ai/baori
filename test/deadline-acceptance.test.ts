import { goProofTests } from './go-proofs/proof-tests.js'

const engine = 'internal/engine/'
const store = 'internal/store/'

// Acceptance test 3 of section 11.4: a deadline passes on a lost answer, and the run retries, asks or fails as its line
// declares. Every proof runs on the fake clock.

goProofTests({
  'AC-11: a passed ticket deadline fails the waiting step and a later post to the ticket is refused as expired': `${engine}TestTD01M7QCASWN89DSES1BGXBVFCCGAC11APassedTicketDeadlineFailsTheStepAndTheTicketStaysRefused`,
  'AC-14: a lost answer leaves its slow step by each exit its line declares': [
    `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
    `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`,
  ],
  'AC-15: two lost answers on a .tries(2) line fail the run with ticket_expired and open no third ticket': `${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`,
  'AC-16: an answer on the first ticket after a retry is refused and only the second ticket resumes the step': `${engine}TestAC16AnAnswerOnTheFirstTicketAfterTheRetryIsRefusedAndOnlyTheSecondResumes`,
  'AC-17: a slow write retried after its deadline carries the same operation id and idempotency key': `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
  'AC-19: the failure of an expired step names the code, step, attempt and deadline but no ticket token': `${engine}TestAC19TheFailureOfAnExpiredStepNamesTheCodeStepAttemptAndDeadlineButNoToken`,
  'AC-21: a run with a deadline is read and written by the previous release': `${store}TestAC21ARunWithADeadlineIsReadAndWrittenByThePreviousRelease`,
  'AC-22: a plan compiled before this change loads and its approval sends no second reminder': `${engine}TestAC22APlanCompiledBeforeB4SendsNoSecondReminder`,
  'AC-23: ticket_expired is a run error code the guard and the error catalog agree on': `${store}TestAC23TicketExpiredIsARunErrorCodeTheCatalogDescribes`,
  'AC-27: test 3 of section 11.4, a lost answer on .tries(n) retries with a fresh deadline and with no handling fails':
    [
      `${engine}TestAC14AC27ALostAnswerOnATriesLineGetsANewAttemptWithAFreshDeadline`,
      `${engine}TestAC15AC27TwoLostAnswersFailTheRunWithTicketExpiredAndOpenNoThirdTicket`,
      `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares/no_handling_fails_the_run_with_ticket_expired_and_alerts`,
    ],
  'AC-28: a lost answer never leaves its run waiting once the deadline passed and the sweep ran': `${engine}TestAC14AC28ALostAnswerLeavesTheWaitByTheOneExitItsLineDeclares`,
  'AC-29: a provider that already did the write under the key returns the first result and records one write': `${engine}TestAC17AC29ASlowWriteRetriedAfterItsDeadlineGoesUnderTheSameOperationIDAndKey`,
})
