import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const learning = (name: string): string => `internal/learning/${name}`

// @obligation AC-68
void test(
  'AC-68: of 10 proposals, the 2 refused never go live and the 8 approved go live only after the checks pass',
  goProof(learning('apply/TestEightOfTenApprovedGoLiveAfterTheChecks')),
)

// @obligation AC-69
void test(
  'AC-69: an approved lesson whose write fails stays waiting and unreadable, offers a retry and is never applied',
  goProof(learning('apply/TestAFailedWriteLeavesTheEntryWaiting')),
)

// @obligation AC-70
void test(
  'AC-70: every rewrite guard fails closed, adds the approved lessons as plain entries and reports the failure',
  goProof(learning('rewrite/TestEveryRewriteGuardFailsClosed')),
)

// @obligation AC-71
void test(
  'AC-71: only learned knowledge is rewritten, never a connected document, and every write is a version with undo',
  goProof(learning('rewrite/TestOnlyLearnedKnowledgeIsRewritten')),
)

// @obligation AC-72
void test(
  'AC-72: a passing rewrite gives the approver where each lesson went, with the proof run again on the result',
  goProof(learning('rewrite/TestTheApproverGetsWhereEachLessonWent')),
)

// @obligation AC-73
void test(
  'AC-73: replay runs the cases through the engine on recorded tool answers only and gives the exact difference',
  goProof(learning('replay/TestReplayUsesRecordedAnswersOnly')),
)

// @obligation AC-74
void test(
  'AC-74: an agent change lesson never writes; one that widens the live agent is refused, the rest leave as tickets',
  goProof(learning('apply/TestAgentChangesLeaveOnlyAsTickets')),
)
