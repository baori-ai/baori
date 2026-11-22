import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const inbox = (name: string): string => `internal/learning/inbox/${name}`

// @obligation AC-43
void test(
  'AC-43: a pending lesson approval is listed by the one approval inbox without Momo run id, and gone once answered',
  goProof(inbox('TestAProposalIsReachableInTheOneInbox')),
)

// @obligation AC-44
void test(
  'AC-44: only approve-lessons, owner and approver answer a lesson, and each answer keeps person, time and version',
  goProof('internal/approvers/TestOnlyLessonApproversMayAnswer'),
)

// @obligation AC-45
void test(
  'AC-45: a double submit, a retry and two approvers together count once, for one knowledge write and one ticket',
  goProof(inbox('TestDoubleAnswersApplyOnce')),
)

// @obligation AC-48
void test(
  'AC-48: undo changes nothing without a passed step-up and restores the previous version with one',
  goProof(inbox('TestUndoWithoutStepUpIsRefused')),
)

// @obligation AC-49
void test(
  'AC-49: the learning counts carry only switches and counts, never business content',
  goProof(inbox('TestCountsCarryNoContent')),
)

// @obligation AC-50
void test(
  'AC-50: a lesson proposal is an approval with a proposal card, and nothing stands beside it',
  goProof(inbox('TestAProposalIsAnApprovalWithAProposalCard')),
)

// @obligation AC-51
void test(
  'AC-51: a correction on the console is kept and starts Momo for that agent at once',
  goProof(inbox('TestTeachStartsMomoAtOnce')),
)
