// @obligation AC-142
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const apply = 'internal/learning/apply/'
const lessons = 'internal/learning/lessons/'

void test(
  'AC-142: test 28 of section 11.4, 8 of 10 approved lessons go live after the checks and an agent lesson leaves as a ticket with its cases',
  goProof(
    `${lessons}TestAGoodLessonIsKeptAsProposedWithItsEvidence`,
    `${apply}TestEightOfTenApprovedGoLiveAfterTheChecks`,
    `${apply}TestAgentChangesLeaveOnlyAsTickets`,
    'internal/learning/replay/TestAnAgentLessonIsNotReplayedButItsCasesAttach',
  ),
)

void test(
  'AC-142: test 29 of section 11.4, no lesson names a person and none widens a permission or budget',
  goProof(`${lessons}TestNeverANameNeverWiden`),
)
