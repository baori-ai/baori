import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const learning = (name: string): string => `internal/learning/${name}`

// @obligation AC-76
void test(
  'AC-76: one brief record renders the ticket and the Claude Code brief with the same lesson, agent, evidence, acceptance lines and cases',
  goProof(learning('brief/TestOneBriefRendersBothReaders')),
)

// @obligation AC-77
void test(
  'AC-77: one ticket exists per lesson, found by the lesson id before a create, through a Jira that fails once or already holds an issue',
  goProof(
    learning('tickets/TestOneTicketPerLesson'),
    learning('tickets/TestARetryAfterALostSaveFindsTheTicketItMade'),
    'internal/store/sqlstore/learntable/TestTicketsAreKeptOnePerLessonAndShipOnce',
  ),
)

// @obligation AC-78
void test(
  'AC-78: with no ticket system or a ticket write that keeps failing the brief is offered on the console and the ticket stays pending',
  goProof(
    learning('tickets/TestNoTicketSystemFallsBackToTheConsole'),
    learning('brief/TestTheConsoleOffersTheBriefToDownloadAndShowsTheReport'),
  ),
)

// @obligation AC-79
void test(
  'AC-79: a done delivery twice marks the lesson shipped once and a reopen is ignored',
  goProof(learning('tickets/TestShippedIsMarkedOnce')),
)

// @obligation AC-80
void test(
  'AC-80: the weekly health report lists the three numbers, the lessons, the fleet top 5 and the anomalies, says when a scan was partial, and names no person',
  goProof(
    learning('health/TestTheWeeklyHealthReport'),
    learning('health/TestTheReportNamesNoPerson'),
  ),
)

// @obligation AC-81
void test(
  'AC-81: a proposal nobody answers in 7 days closes as not answered with no refused record',
  goProof(learning('brief/TestAnExpiredProposalClosesAsNotAnswered')),
)

// @obligation AC-82
void test(
  'AC-82: the licence check allows only the granted snapshot and baori dev, and fails closed otherwise',
  goProof(learning('licence/TestTheLicenceCheckFailsClosed')),
)

// @obligation AC-83
void test(
  'AC-83: with no grant or a stale snapshot the Momo switch shows disabled, nothing is scheduled and no budget is spent',
  goProof(learning('switch/TestNoGrantDisablesTheSwitchAndSpendsNothing')),
)

// @obligation AC-84
void test(
  'AC-84: setup is switch, confirm what it found, done',
  goProof(learning('switch/TestSetupIsSwitchConfirmDone')),
)
