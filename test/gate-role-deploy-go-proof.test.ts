// @obligation AC-25 AC-26 AC-32 AC-33 AC-34 AC-37
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const gate = (name: string): string => `internal/egret/location/${name}`

void test(
  'AC-25: a signed upload for an attached environment deploys through Driver.Deploy',
  goProof(gate('TestAC25ASignedUploadForAnAttachedEnvironmentDeploysThroughDriverDeploy')),
)

void test(
  'AC-26: refused uploads answer their code and are listed in refused_releases',
  goProof(gate('TestAC26RefusedUploadsAnswerTheirCodeAndAreListedInRefusedReleases')),
)

void test(
  'AC-26: a Driver.Deploy failure takes the pinned rollback through Driver.Deploy',
  goProof(gate('TestAC26ADeployFailureTakesThePinnedRollbackThroughDriverDeploy')),
)

void test(
  'AC-26: the path and the desired road are checked before the gate',
  goProof(gate('TestAC26ThePathAndTheRoadAreCheckedBeforeTheGate')),
)

void test(
  'AC-26: the deploy gate fails closed without its parts',
  goProof(gate('TestAC26TheDeployGateFailsClosedWithoutItsParts')),
)

void test(
  'AC-32: no role ARN refuses every gate call with location-role-missing',
  goProof(gate('TestAC32NoRoleARNRefusesEveryGateCallWithLocationRoleMissing')),
)

void test(
  'AC-32: a driver that cannot be built for another reason is a driver failure',
  goProof(gate('TestAC32ADriverThatCannotBeBuiltForAnotherReasonIsADriverFailure')),
)

void test(
  'AC-33: a role that cannot be assumed is refused at once and the next call assumes again',
  goProof(gate('TestAC33ARoleThatCannotBeAssumedIsRefusedAtOnceAndTheNextCallAssumesAgain')),
)

void test(
  'AC-34: a repeated deploy returns the first outcome and deploys once',
  goProof(gate('TestAC34ARepeatedDeployReturnsTheFirstOutcomeAndDeploysOnce')),
)

void test(
  'AC-26: the pinned rollback target survives a restart',
  goProof(gate('TestAC26ThePinnedRollbackTargetSurvivesARestart')),
)

void test(
  'AC-34: a repeated deploy after a restart returns the first outcome',
  goProof(gate('TestAC34ARepeatedDeployAfterARestartReturnsTheFirstOutcome')),
)

void test(
  'AC-34: a roll forward to an earlier release deploys it; only the live release is a repeat',
  goProof(gate('TestAC34ARollForwardToAnEarlierReleaseDeploysIt')),
)

void test(
  'AC-26: a failed rollback, or a live release that cannot be kept, is listed in refused_releases',
  goProof(
    gate('TestAC26AFailedRollbackIsListedInRefusedReleases'),
    gate('TestAC26ALiveReleaseThatCannotBeKeptIsRefused'),
  ),
)

void test(
  'AC-26: an upload replayed to another location is refused',
  goProof(gate('TestAC26AnUploadReplayedToAnotherLocationIsRefused')),
)

void test(
  "AC-26: the deploy route checks the main pipeline's rotated trusted root",
  goProof(
    gate('TestAC26TheDeployRouteTakesARootTheMainPipelineRotatedTo'),
    'internal/egret/apply/TestAC26TheDeployPipelineChecksTheRootTheMainPipelineHolds',
  ),
)

void test(
  'AC-32: the gate codes answer their status with their own sentence',
  goProof('internal/egret/chain/TestAC32TheGateCodesAnswerTheirStatusWithTheirOwnSentence'),
)

void test('AC-37: the AWS driver doc gives the written steps for the customer role', () => {
  const doc = readFileSync(new URL('../docs/drivers/aws.md', import.meta.url), 'utf8')
  const start = doc.indexOf("## The customer's own role for the location gate")
  assert.ok(start >= 0, 'the customer role section is missing')
  const section = doc.slice(start, doc.indexOf('\n## ', start + 1))
  for (const needed of [
    '"sts:AssumeRole"',
    '"sts:ExternalId"',
    'StringEquals',
    'go run ./cmd/awspolicy',
    'aws:MultiFactorAuthPresent',
    'BAORI_LOCATION_ROLE_ARN',
    'BAORI_LOCATION_EXTERNAL_ID',
    'location-role-missing',
    'location-role-refused',
  ]) {
    assert.ok(section.includes(needed), `the customer role steps do not name ${needed}`)
  }
})
