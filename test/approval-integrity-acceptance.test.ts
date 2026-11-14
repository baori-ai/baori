import { test } from 'node:test'

import { proves } from './go-proofs/package-proof.js'
import { goProof } from './go-proofs/runner.js'

void test(
  'AC-4: an approval answer from another machine is refused whatever its key, and the same answer from loopback still works',
  goProof('internal/server/TestAC4AnAnswerFromAnotherMachineIsRefusedWhateverItsKey'),
)

void test(
  'TD-01M6JRYSMH: the dev key from another machine is refused on fakes',
  goProof('internal/door/TestTD01M6JRYSMHTheDevKeyFromAnotherMachineIsRefusedOnFakes'),
)

const server = 'internal/server/'

void test(
  'AC-1: a console answer by an ineligible approver or the run starter is refused with the same error as Slack and the API',
  goProof(`${server}TestAC1AndAC3AConsoleAnswerMeetsTheSameRoleAndStarterCheckAsSlack`),
)

void test(
  'AC-1: an API answer meets the same check',
  goProof(`${server}TestAC1AndAC3AnAPIAnswerMeetsTheSameRoleAndStarterCheckAsSlack`),
)

void test(
  'AC-3: a person not among the approvers is refused on every channel and no write is sent',
  goProof(`${server}TestAC1AndAC3ASlackPressMeetsTheSameRoleAndStarterCheck`),
)

void test(
  'AC-2: a console answer whose typed name has the role is recorded for that person and the write runs',
  goProof(`${server}TestAC2AConsoleAnswerByANameWithTheRoleIsRecordedForThatPersonAndTheWriteRuns`),
)

void test(
  'AC-47: a refused approval answer records the channel, who answered and when',
  goProof(`${server}TestAC47ARefusedConsoleAnswerRecordsTheChannelWhoAnsweredAndWhen`),
)

void test(
  'AC-6: a plan whose approval binds refund while a sub-agent in its reach holds another write named refund fails to load',
  goProof(
    'internal/plan/TestAC6AnApprovalWhoseBoundWriteSharesItsIDWithASubAgentWriteIsRefusedAtLoad',
  ),
)

void test(
  'TD-01M6JPV7PP: every approval binds exactly one write in its reach',
  goProof('internal/plan/TestTD01M6JPV7PPEveryApprovalBindsExactlyOneWriteInItsReach'),
)

void test(
  'AC-7: a plan whose approval binds a write inside a group whose orUse is a write mapping 99999 is refused at load and nothing is sent',
  goProof('internal/engine/TestAC7AWriteInTheOrUseOfAGroupHoldingABoundWriteIsRefusedAtLoad'),
)

void test(
  'TD-01M6JRYPCP: a write in the orUse of a group holding a bound write is refused at load',
  goProof('internal/engine/check/TestTD01M6JRYPCPAFallbackStandingInForABoundWriteIsNamed'),
)

void test(
  "AC-10: a plain write whose tool has a required input refuses the /map answers {}, {input:null} and {input:'x'} and never calls /execute",
  goProof('internal/engine/TestAC10AMalformedMapAnswerOnAPlainWriteIsRefusedAndNeverExecuted'),
)

void test(
  'TD-01M6JTNX3K: a well-formed /map answer still sends, and a tool with no schema takes any object',
  goProof(
    'internal/engine/TestTD01M6JTNX3KAWellFormedMapAnswerStillSendsAndAToolWithNoSchemaTakesAnyObject',
  ),
)

void test(
  'AC-11: when approval A changes the currency of a write, a later approval B whose condition reads the currency is asked and the write waits for it',
  goProof(
    'internal/engine/TestAC11ACurrencyChangedOnOneApprovalAsksTheLaterConditionedApprovalAndTheWriteWaits',
  ),
)

void test(
  'AC-12: each change to a canChange field is either limited or makes every later conditioned approval on that write ask again, and a later condition sees the changed value',
  goProof(
    'internal/engine/TestAC12EachChangeIsLimitedOrAsksTheLaterApprovalAndALaterConditionSeesIt',
  ),
)

void test(
  'TD-01M6JMVC1N: a change to a field with no order is named on the binding',
  goProof('internal/store/approval/TestTD01M6JMVC1NAChangeToAFieldWithNoOrderIsNamed'),
)

void test(
  'AC-13: in live mode a connector tool pinned as write but planned as a read is refused and nothing is sent',
  goProof(
    'internal/engine/TestAC13InLiveModeAToolPinnedAsAWriteAndPlannedAsAReadIsRefusedAndNothingIsSent',
  ),
)

void test(
  'TD-01M6ZFH7QS: a read pinned as a write is refused at load',
  goProof('internal/engine/grant/TestTD01M6ZFH7QSAReadPinnedAsAWriteIsRefusedAtLoad'),
)

void test(
  'AC-5: an approval that is already answered or has expired refuses a second answer from the same or another channel, and the write never runs twice',
  goProof(
    'internal/server/TestASecondAnswerOverTheAPIIsRefused',
    'internal/server/TestAC8ASecondPressOfTheSameButtonChangesNothing',
    'internal/server/TestAC7OneIdentityInSlackAndTheConsoleCountsOnce',
    'internal/server/TestEveryLateAnswerAnswersConflictWithTheSentence',
    'internal/server/TestAC16APressAtTheDeadlineIsLateAndOneTickBeforeCounts',
  ),
)

void test(
  'AC-8: given an agent with .step(SubAgent).orUse(Fallback), when the developer runs the build, then it fails with the new catalog code naming the file and line',
  proves('compile-or-use.test.ts', '^AC-8: '),
)

void test(
  'AC-9: given the same agent, when the compile test runs, then it asserts the catalog code and that no plan was written, so a silent drop fails the test',
  proves('compile-or-use.test.ts', '^AC-9, '),
)
