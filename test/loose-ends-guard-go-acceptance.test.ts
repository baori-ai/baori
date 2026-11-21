import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`
const server = (name: string): string => `internal/server/${name}`
const wait = (name: string): string => `internal/entrywait/${name}`

void test(
  'AC-18, TD-01M7CQJ7BMHN65QHJB8S5KNPH8: second-guard-does-not-double-count-spend, and a repeated settle is ignored',
  goProof(
    'internal/store/spend/TestTD01M7CQJ7BMHNAc18SecondGuardDoesNotDoubleCountSpend',
    'internal/store/spend/TestTD01M7CQJ7BMHNAc18ASettleOrReleaseForACallAlreadySettledIsIgnored',
    'internal/store/spend/TestTD01M7CQJ7BMHNAc18AGuardThatStoppedWithoutClosingLeavesItsReservationsToSettle',
    'internal/store/spend/TestTD01M7CQJ7BMHNAc18AGuardThatCannotNameItselfDoesNotOpen',
  ),
)

void test(
  'AC-36, TD-01M75WA7RBS44WP8S8SNSXDWXY: entry-returns-output-on-the-way-in, clamped to a cap of 25s by default and 60s at most',
  goProof(
    server('TestTD01M75WA7RBAC36EntryReturnsOutputOnTheWayIn'),
    server('TestTD01M75WA7RBAC36PastTheCapTheCallerGets202WithTheRunID'),
    server('TestTD01M75WA7RBAC36MCPToolsCallWaitsTheSameWay'),
    wait('TestTD01M75WA7RBAc36TheCapIsTwentyFiveSecondsByDefaultAndSixtyAtMost'),
    wait('TestTD01M75WA7RBAc36APreferWaitIsReadAndClampedNeverRefused'),
    wait('TestTD01M75WA7RBAc36AWaitPastItsTimeOrACallerGoneGivesNothing'),
    'cmd/guard/TestTD01M75WA7RBAc36TheWaitCapIsTwentyFiveSecondsAndAnOperatorMayRaiseItToSixty',
  ),
)

void test(
  'AC-37: a caller past the wait limit gets 202 at once, and a wait ends on the finish signal with no polling',
  goProof(
    server('TestTD01M75WA7RBAC37ACallerPastTheWaitLimitGets202AtOnce'),
    wait('TestTD01M75WA7RBAc37TheWaitEndsOnTheFinishSignalWithNoPolling'),
  ),
)

void test(
  'AC-38: another caller holding a run id is refused its output and status, and the starter reads it',
  goProof(server('TestTD01M75WA7RBAC38AnotherCallerHoldingTheRunIDIsRefused')),
)

void test(
  'AC-39, TD-01M6HPC6M2YEGW0RZM54FD4EV3: events-not-blocked-by-driven-run, nor an answer beside a long sibling',
  goProof(
    server('TestTD01M6HPC6M2YEAC39EventsAreNotBlockedByADrivenRun'),
    engine('TestTD01M6HPC6M2YEAC39AnEventIsNotBlockedByARunBeingDriven'),
    engine('TestTD01M6HPC6M2YEAC39AnAnswerOnARunWithALongSiblingIsNotBlocked'),
  ),
)

void test(
  'AC-39, TD-01M6HPC6M2YEGW0RZM54FD4EV3: an event behind a driven run is answered queued, and delivered only when the run takes it',
  goProof(
    engine('TestTD01M6HPC6M2YEAC39AnEventBehindADrivenRunIsQueuedNotDeliveredUntilTheRunTakesIt'),
  ),
)

void test(
  'AC-40, TD-01M6KW9YJMKWRH6SFMF68WM8P0: gate-handover-tells-the-team through the outbox and each role holder',
  goProof(
    engine('TestTD01M6KW9YJMAC40GateHandoverTellsTheTeam'),
    'internal/approvers/TestTD01M6KW9YJMAc40HoldingNamesEachPersonWithTheRoleAndTheirChannels',
  ),
)
