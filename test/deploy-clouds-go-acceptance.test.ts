// W10G, Go deploy targets and guard wiring: the Go deploy registers azure, gcp and digitalocean, stops before any
// cloud change when a prefixed credential or the location is missing, pushes the agent image with each cloud's
// registry login held in memory, rolls back to a kept release with no build, push or sign, and the guard wires the
// branch, wait-expiry and delivery keyed wakes. Each Go test runs alone through goProof.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const deploy = 'cmd/deploy/'
const guard = 'cmd/guard/'
const aws = 'internal/drivers/aws/driver/'
const lambda = 'internal/drivers/aws/lambda/'

const read = (path: string): string => readFileSync(join(root, path), 'utf8')

// @obligation SV-98
// @obligation AC-60
void test(
  'AC-60: the Go deploy registers azure, gcp and digitalocean and pushes and deploys by digest with the login in memory',
  goProof(
    `${deploy}TestAC60TheGoDeployRegistersAzureGcpAndDigitaloceanEachBuildingItsDriverFromPrefixedCredentials`,
    `${deploy}TestAC60EachCloudPushesTheAgentImageWithItsRegistryLoginHeldInMemoryThroughTheRealDriver`,
    `${deploy}TestAC60EachCloudDeploysTheSignedAgentImageByDigestThroughTheRealDriver`,
    `${deploy}TestAC60APushToARepositoryOutsideTheCloudsRegistryIsRefusedBeforeAnyPush`,
    `${deploy}TestAC60PrintPinGivesTheReleaseSignedPinBundleBesideThePin`,
  ),
)

// @obligation SV-98
// @obligation AC-61
void test(
  'AC-61: a missing prefixed credential or location stops the deploy before any cloud change, naming the setting',
  goProof(
    `${deploy}TestAC61AMissingCredentialUnderThePrefixStopsTheDeployNamingExactlyThatKey`,
    `${deploy}TestAC61AMissingLocationStopsTheDeployNamingTheFlagToGive`,
    `${deploy}TestAC61EachCloudStopsBeforeAnyCloudChangeWhenACredentialOrTheRegionIsMissing`,
  ),
)

// @obligation AC-62
void test(
  'AC-62 (Go half): a kept release is redeployed with no build, push or sign, checked with the customer key only',
  goProof(
    `${deploy}TestAC62EachCloudRollsBackToAKeptReleaseThroughTheRealDriverWithNoBuildPushOrSign`,
    `${deploy}TestAC62RollbackPointsBackAtTheKeptDigestWithNoBuildPushOrSignAndARerunEndsThere`,
    `${deploy}TestAC62AKeptImageFromBeforeARuntimeUpgradeIsDeployedByDigestWhenTheDriverNoLongerHoldsIt`,
    `${deploy}TestAC62ARecordSignedWithItsOwnKeyIsRefusedBeforeAnyCloudCall`,
    `${deploy}TestAC62ABreakingMarkerTheSignedPayloadBindsCannotBeDeletedFromTheRecord`,
  ),
)

// @obligation AC-15
void test(
  'AC-15: a Lambda deploy sets two branch retries on its version and lets the function invoke only itself',
  goProof(
    `${aws}TestAC15TheRuntimeRoleMayInvokeOnlyTheFunctionsOwnARNAndItsOwnVersions`,
    `${aws}TestAC15DeploySetsTheBranchRetriesOnTheVersionItPublished`,
    `${lambda}TestAC15TheSelfInvokePolicyAllowsOnlyInvokingTheFunctionsOwnARNAndVersions`,
  ),
)

// @obligation SV-9A
// @obligation AC-63
void test(
  'AC-63: TestAC63TheKeyedWakesReachTheBranchDeadlineAndDeliveryHandlersAndLogEachWithItsRun',
  goProof(
    `${guard}TestAC63TheKeyedWakesReachTheBranchDeadlineAndDeliveryHandlersAndLogEachWithItsRun`,
  ),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63GuardWakeAnswersABranchWakeForAnotherWorkspaceSweptAndLogsItRefused',
  goProof(`${guard}TestAC63GuardWakeAnswersABranchWakeForAnotherWorkspaceSweptAndLogsItRefused`),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63ThroughTheServeWiringTheFirstDeliveryIsTriedInlineAndLeftToTheWakeWhenItFails',
  goProof(
    `${guard}TestAC63ThroughTheServeWiringTheFirstDeliveryIsTriedInlineAndLeftToTheWakeWhenItFails`,
  ),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63ThroughTheServeWiringTheOwnerResendsAFailedDeliveryAndNoOneElseReachesIt',
  goProof(
    `${guard}TestAC63ThroughTheServeWiringTheOwnerResendsAFailedDeliveryAndNoOneElseReachesIt`,
  ),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63BranchWakesAreAnAsyncSelfInvokeOnLambdaAndNoneOnAServer',
  goProof(`${guard}TestAC63BranchWakesAreAnAsyncSelfInvokeOnLambdaAndNoneOnAServer`),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63GuardWakeHoldsItsWakesInTheStoreOnACloudInstall',
  goProof(`${guard}TestAC63GuardWakeHoldsItsWakesInTheStoreOnACloudInstall`),
)
// @obligation AC-63
void test(
  'AC-63: TestAC63GuardWakeDueFiresTheHeldWakesOfACloudInstallOnce',
  goProof(`${guard}TestAC63GuardWakeDueFiresTheHeldWakesOfACloudInstallOnce`),
)

// @obligation SV-9B
// @obligation AC-64
void test('AC-64: the decisions cite OQ11 and OQ12 and the owner direction, and progress names the change', () => {
  const decisions = read('docs/decisions-during-build.md')
  for (const said of ['OQ11', 'OQ12', 'the owner directed the build on 28 November 2026'])
    assert.ok(decisions.includes(said), `docs/decisions-during-build.md does not say ${said}`)
  assert.ok(read('docs/progress.md').includes('01M8HT3D7RWRDKE506V8H6E9JV'))
  assert.ok(read('docs/instructions/tech-debt/overview.md').length > 0)
})
