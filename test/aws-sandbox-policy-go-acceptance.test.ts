import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const driver = (name: string): string => `internal/drivers/aws/driver/${name}`

void test(
  'AC-1: the scoped policy places each action on its own resource',
  goProof(driver('TestAC1ScopedPolicyPlacesEachActionOnItsResource')),
)

void test(
  'AC-1: the scoped policy passes baori roles only to Lambda and the scheduler',
  goProof(driver('TestAC1ScopedPolicyPassesBaoriRolesOnlyToLambdaAndTheScheduler')),
)

void test(
  'AC-1: the scoped policy puts the image rights on the repository and the rest on every resource',
  goProof(driver('TestAC1ScopedPolicyPutsImageRightsOnTheRepositoryAndTheRestOnEveryResource')),
)

void test(
  'AC-2: the scoped policy grants every needed action once and no other',
  goProof(driver('TestAC2ScopedPolicyGrantsEveryNeededActionOnceAndNoOther')),
)

void test(
  'AC-2: the scoped policy refuses an action it cannot place',
  goProof(driver('TestAC2ScopedPolicyRefusesAnActionItCannotPlace')),
)

void test(
  'AC-3: the scoped policy refuses inputs outside the account',
  goProof(driver('TestAC3ScopedPolicyRefusesInputsOutsideTheAccount')),
)
