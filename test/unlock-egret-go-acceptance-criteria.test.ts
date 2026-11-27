import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Acceptance criteria of unlock-egret proved by Go tests: each test runs the Go tests that carry its id.

// @obligation AC-21
void test(
  'AC-21: a person-signed rollback runs an earlier approved release and one outside the rules is refused',
  goProof(
    'internal/egret/road/TestUE16APersonSignedRollbackRunsAnEarlierApprovedRelease',
    'internal/egret/road/TestUE16ARollbackOutsideTheRulesIsRefused',
  ),
)

// @obligation AC-60
void test(
  'AC-60: a fresh statement whose sign-in is past its expiry is refused',
  goProof('internal/egret/apply/TestAc60AnExpiredSignInInAFreshStatementIsRefused'),
)

// @obligation AC-64
void test(
  'AC-64: each refusal of the view link has its own plain sentence',
  goProof('internal/egret/viewlink/TestUE29EachRefusalOfTheViewHasItsOwnPlainSentence'),
)
