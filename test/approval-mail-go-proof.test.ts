import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-154: an opened approval sends one email whose first submit answers and lets the run go on, and a second records nothing',
  goProof(
    'internal/mailconfirm/TestAC154AnOpenedApprovalSendsOneEmailWhoseFirstSubmitAnswersAndSecondRecordsNothing',
  ),
)

void test(
  'AC-154: a live guard started from its files mails the approver of an opened approval',
  goProof('cmd/guard/TestAC154ALiveGuardMailsTheApproverOfAnOpenedApproval'),
)
