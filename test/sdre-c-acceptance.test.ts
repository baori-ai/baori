import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const driver = (name: string): string => `internal/drivers/aws/driver/${name}`

// @obligation SD-03
// @obligation AC-10
void test(
  'SD-03 AC-10: the scoped policy grants the four role writes only with the pinned boundary and denies boundary edits',
  goProof(driver('TestAC10ScopedPolicyConditionsRoleWritesOnTheBoundary')),
)

// @obligation AC-11
void test(
  'AC-11: an install made before the boundary is refused before any change, then each role gets the boundary',
  goProof(driver('TestAC11ExistingInstallRefusesThenAttachesTheBoundary')),
)

// @obligation AC-11
void test(
  'AC-11: an administrator and the root user are accepted, only the scoped grant made before the boundary is refused',
  goProof(driver('TestAC11AdminAndRootAreAcceptedWhileOnlyTheOldScopedGrantIsRefused')),
)

// @obligation AC-12
void test(
  'AC-12: the boundary refusal names what is missing, who fixes it and the next step',
  goProof(driver('TestAC12BoundaryRefusalNamesWhatWhoAndNextStep')),
)

// @obligation AC-13
void test(
  'AC-13: a boundary attach stopped halfway reruns safely and names the roles still without it',
  goProof(driver('TestAC13PartialAttachRerunsSafely')),
)
