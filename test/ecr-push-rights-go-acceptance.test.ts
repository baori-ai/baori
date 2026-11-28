// @obligation AC-5 @obligation AC-6 @obligation LW-02
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const driver = (name: string): string => `internal/drivers/aws/driver/${name}`
const ecr = (name: string): string => `internal/drivers/aws/ecr/${name}`

void test(
  'AC-5: the registry token right is alone on every resource and the push rights are on the repository only',
  goProof(driver('TestAC5RegistryTokenIsAloneOnEveryResourceAndPushRightsOnTheRepositoryOnly')),
)

void test(
  'AC-5: the needed rights hold the registry token and the five push rights and no delete or lifecycle right',
  goProof(driver('TestAC5NeededHoldsTheTokenAndPushRightsAndNoDeleteOrLifecycleRight')),
)

void test(
  'AC-5: the registry token is fetched on the endpoint seam and never printed',
  goProof(ecr('TestAC5TheTokenIsFetchedFromTheSeamSignedForTheRegistryAPI')),
)

void test(
  'AC-5: no error or format of the registry token holds its credential',
  goProof(ecr('TestAC5TheTokenNeverPrintsAndNoErrorHoldsIt')),
)

void test(
  'AC-6: the access check names every missing push right and only those',
  goProof(driver('TestAC6VerifyAccessNamesEveryMissingPushRightAndOnlyThose')),
)

void test(
  'AC-6: the access check asks about the image and push rights on the base image repository only',
  goProof(driver('TestAC6VerifyAccessSimulatesTheImageAndPushRightsOnTheBaseImageRepository')),
)
