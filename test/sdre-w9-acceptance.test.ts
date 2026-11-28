import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-17
void test(
  'AC-17: a connector wired the real way with a declared trust policy digest refuses until the policy is held',
  goProof('cmd/connector/TestAC17WiredConnectorRefusesUntilTheDeclaredPolicyIsHeld'),
)

// @obligation AC-27
void test(
  'AC-27: the erase route answers 409 naming BAORI_ERASE_SALT when the guard has no erase salt',
  goProof('cmd/guard/TestAC27TheEraseRouteAnswersConflictWithoutSalt'),
)

// @obligation AC-27
void test(
  'AC-27: the subjects handler maps a missing erase salt to 409',
  goProof('internal/subjects/TestAC27AnEraseWithNoSaltAnswersConflict'),
)

// @obligation AC-28
void test(
  'AC-28: the older memory keys note reaches the erase answer on the service and the guard route',
  goProof('cmd/guard/TestAC28TheEraseAnswerCarriesTheOlderKeysNote'),
)

// @obligation AC-28
void test(
  'AC-28: each part note is collected into the erase answer',
  goProof('internal/subjects/TestAC28EachPartsNoteReachesTheEraseAnswer'),
)

// @obligation AC-19
void test(
  'AC-19: the connector builder proxy names the build in each refusal line',
  goProof('cmd/connector/TestAC19TheConnectorProxyNamesTheBuildInEachRefusal'),
)
