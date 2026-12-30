// @obligation AC-46 AC-47 AC-49 AC-50
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const gate = (name: string): string => `internal/egret/location/${name}`
const connector = (name: string): string => `cmd/connector/${name}`

void test(
  'AC-46: an environment attached before keeps its id, and one two locations hold takes no deploy',
  goProof(
    gate('TestAC46AnEnvironmentAttachedBeforeKeepsItsIDAndNothingIsMadeTwice'),
    gate('TestAC46ADeployToAnEnvironmentTwoLocationsHoldIsRefusedNamingBoth'),
  ),
)

void test(
  'AC-47: each location answers the secrets path its driver really keeps',
  goProof(
    connector('TestAC47TwoLocationsEachAnswerTheirOwnRealSecretsPath'),
    gate('TestAC47ADeployAnswersTheSecretsPathTheDriverKeeps'),
  ),
)

void test(
  'AC-49: a signed deploy is accepted by the real AWS driver under the image key',
  goProof(connector('TestAC49ASignedDeployIsAcceptedByTheRealAWSDriverUnderTheImageKey')),
)

void test(
  'AC-50: a wrong, a missing and an unreadable image key each have their own answer',
  goProof(
    connector('TestAC50AnImageSignedWithAnotherKeyIsRefusedWithItsOwnCode'),
    connector('TestAC50AGateWithNoImageKeyRefusesEveryDeployAndStillStopsAndWakes'),
    connector('TestAC50AnImageKeyThatCannotBeReadStopsTheStart'),
    gate('TestAC50TheImageKeyRefusalsHaveTheirOwnCodesAndRollNothingBack'),
  ),
)
