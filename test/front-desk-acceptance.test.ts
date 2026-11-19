import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const desk = 'internal/store/frontdesk/'
const suite = 'internal/store/conformance/frontdesk/'
const table = 'internal/store/sqlstore/desktable/'
const embedded = 'internal/store/embedded/'
const postgres = 'internal/store/postgres/'
const waiting = 'internal/entrywait/'
const door = 'internal/door/'

const inside = `${desk}TestAC1FrontDeskConformanceOnTheInProcessDesk`
const onFile = `${embedded}TestAC1FrontDeskConformanceOnTheEmbeddedStore`
const onTable = `${table}TestAC1TheTablePassesTheFrontDeskSuite`
const onPostgres = `${postgres}TestAC1FrontDeskConformanceOnPostgres`

void test(
  'AC-1: the one front desk suite passes on the memory store, the embedded file and Postgres',
  optInProof(inside, onFile, onTable, onPostgres),
)
void test(
  'AC-2: a new backend is wired by passing the one suite, which fails a backend that keeps nothing',
  goProof(
    `${suite}TestAC2TheOneSuitePassesTheInProcessDesk`,
    `${suite}TestAC2ABackendThatKeepsNothingFailsEveryCheck`,
  ),
)
void test(
  'AC-3: an item is read only before its expiry on every backend (acceptance test 9)',
  optInProof(inside, onFile, onPostgres),
)
void test(
  'AC-4: the run database wins over a card, and a moved note leaves the desk (acceptance test 9)',
  goProof(
    `${desk}TestAC4ACardThatDisagreesLosesToTheRunDatabase`,
    `${desk}TestAC4AMovedNoteLeavesTheDeskOnlyOnceItIsKept`,
  ),
)
void test(
  'AC-5: a value over 64 KiB is refused before the write on each backend',
  optInProof(inside, onFile, onPostgres),
)
void test(
  'AC-6: version 11 steps down freely and version 10 data survives',
  goProof(
    `${embedded}TestAC6Version11StepsDownFreelyAndVersion10DataSurvives`,
    `${table}TestAC6TheWayDownDropsOnlyTheFrontDeskAndTheReceivedIndex`,
  ),
)
void test(
  'AC-7: the memory store keeps the same expiry, put-if-absent and increment rules',
  goProof(inside, `${desk}TestAC7AFullInProcessDeskSweepsThenRefusesANewKey`),
)
void test(
  'AC-8: one of many only-if-absent writers wins, increments count exactly, an expired row is replaced',
  optInProof(inside, onFile, onPostgres),
)
void test(
  'AC-9: one tenant never reads or claims the item of another',
  optInProof(inside, onFile, onPostgres),
)
void test(
  'AC-10: polls while the card is fresh read no run and the end is confirmed once',
  goProof(`${waiting}TestAC10PollsWhileTheCardIsFreshReadNoRunAndTheEndIsConfirmedOnce`),
)
void test(
  'AC-11: wake claims, repeats and a rate limit on the desk are handled once, and a window restarts',
  goProof(
    `${desk}TestAC11ARepeatInsideItsWindowIsClaimedOnce`,
    `${desk}TestAC11ARateLimitWindowRestartsWithTheSameAllowance`,
  ),
)
void test(
  'AC-12: an unreachable desk answers retry later, lets nothing through and never wakes the run database',
  goProof(
    `${door}TestAC12AnUnreachableDeskAnswersRetryLaterAndNeverWakesTheRunDatabase`,
    `${desk}TestAC12RepeatsAndLimitsOnAnUnreachableDeskAreRefused`,
    `${table}TestAC12AnUnreachableTableAnswersUnreachableOnEveryCall`,
    `internal/tickets/TestAC12ATicketAnswerOnAnUnreachableDeskIsToldToRetryLater`,
  ),
)
void test(
  'AC-14: erasure removes the status card and the approval copy (acceptance test 10, front desk part)',
  goProof(`${desk}TestAC14ErasureRemovesTheStatusCardAndTheApprovalCopy`),
)
void test(
  'AC-15: exactly one caller of a burst takes the last slot, by one insert-or-increment statement',
  optInProof(inside, onFile, onPostgres),
)

const tickets = 'internal/tickets/'

void test(
  'AC-16: many senders of one answer at once apply it exactly once (acceptance test 2)',
  goProof(`${tickets}TestAC16ManySendersOfOneAnswerApplyItOnce`),
)
void test(
  'AC-19: the same answer again gets the outcome of the first, from the ticket check',
  goProof(
    `${tickets}TestAC19AC20ARepeatIsAnsweredFromTheTicketCheckAndADifferentAnswerLoses`,
    `${tickets}TestFR19ALostTicketCheckCostsOneReadAndNeverASecondApply`,
  ),
)
void test(
  'AC-20: a different answer is refused as already answered, the first answer won, and logged',
  goProof(
    `${tickets}TestAC20ADifferentAnswerIsRefusedAsAlreadyAnsweredAndLogged`,
    `${tickets}TestAC19AC20ARepeatIsAnsweredFromTheTicketCheckAndADifferentAnswerLoses`,
  ),
)
