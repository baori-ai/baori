// @obligation AC-16
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const observe = (name: string): string => `internal/egret/observe/${name}`

void test(
  'AC-16: the approval list carries role codes alone, never a name or an email',
  goProof(observe('TestAC16TheApprovalListCarriesRoleCodesAlone')),
)

void test(
  'AC-16: approval details are bounded and a guard that does not answer gives none',
  goProof(observe('TestAC16ApprovalDetailsAreBoundedAndAnUnansweredGuardGivesNone')),
)

void test(
  'AC-16: the observer fills the approvals from the lister',
  goProof(observe('TestAC16TheObserverFillsApprovalsFromTheLister')),
)
