// The Google Cloud driver of the B28 contract (change 01M8HT3D7RWRDKE506V8H6E9JV, workstream W8): Cloud Run services
// and jobs, Cloud SQL for PostgreSQL over the built-in unix socket, Artifact Registry and one Cloud Scheduler tick, all
// over plain HTTPS through drivers/rest, proven by the Go tests named below on an httptest fake of the documented
// Google Cloud shapes.
// @obligation AC-46
// @obligation AC-47
// @obligation AC-48
// @obligation AC-49
// @obligation AC-50
// @obligation SV-80
// @obligation SV-81
// @obligation SV-82
// @obligation SV-83
// @obligation SV-84
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const gcp = 'internal/drivers/gcp/'

// @obligation AC-46
// @obligation SV-80
void test('AC-46: docs/drivers/gcp.md answers every capability question with dated sources and the standing cost', async () => {
  const doc = await readFile(join(root, 'docs/drivers/gcp.md'), 'utf8')
  const server = await readFile(join(root, 'docs/drivers/server.md'), 'utf8')
  const asked = [...server.matchAll(/^### (.+)$/gm)].map((match) => match[1] ?? '').slice(0, 9)
  assert.equal(asked.length, 9)
  for (const heading of asked)
    assert.ok(doc.includes(`### ${heading}`), `gcp.md lacks ### ${heading}`)
  assert.match(doc, /^### Account concurrency limits and reserved capacity$/m)
  assert.match(doc, /^## Sources$/m)
  assert.ok(
    (doc.match(/read 28 November 2026/g) ?? []).length >= 8,
    'every source carries the date it was read',
  )
  assert.match(doc, /Standing monthly cost/)
  assert.match(doc, /Least-privilege role/)
  assert.match(doc, /Workload Identity Federation/)
  assert.match(doc, /drivers\.ErrNotSupported/)
  assert.doesNotMatch(doc, /\u2014/u)
})

// @obligation AC-47
// @obligation SV-81
void test(
  'AC-47: the Google Cloud driver passes drivertest.Run unchanged on the fake and attaches one labelled set with no VPC',
  goProof(
    `${gcp}TestAC47TheGoogleCloudDriverPassesDrivertestOnFakesOfTheDocumentedShapes`,
    `${gcp}TestAC49AttachMakesTheServiceTheSmallDatabaseTheRegistryAndTheMinuteTickWithNoVPC`,
    `${gcp}TestAC49ALaterAttachChangesNoSettingAlreadySetAndMakesNoSecondResource`,
    `${gcp}TestAC49CreateLocationMakesTheDockerRepositoryOnceLabelledWithTheLocationTags`,
    `${gcp}TestAC49AnAttachStopsAtTheFirstRefusedCallWithTheRefusalAndNoSecret`,
    `${gcp}TestAC49AnAttachWithNoBaseImageOrTagsTooLongForTheSchedulerIsRefusedWithTheFix`,
    `${gcp}TestAC49EveryMethodRefusesAnEnvironmentOrLocationItDidNotAttach`,
    `${gcp}TestAC49InventoryReadsEveryPageKeepsOnlyManagedResourcesInTheRegionAndDecodesTheSchedulerTags`,
    `${gcp}TestAC49WithNoHeldWakesSchedulerTheWakeMethodsAndTheControlsSayTheyAreNotSupported`,
  ),
)

// @obligation AC-48
// @obligation SV-82
void test(
  'AC-48: the sign-in is an RS256 JWT from SignJWT exchanged for a held token, and VerifyAccess names each permission not granted',
  goProof(
    `${gcp}TestAC48TheSignInIsAnRS256JWTFromSignJWTExchangedAtTheGoogleTokenEndpoint`,
    `${gcp}TestAC48TheTokenIsHeldInMemoryAndFetchedAgainShortlyBeforeItExpires`,
    `${gcp}TestAC48ARefusedTokenIsDroppedAndASecondSignInRuns`,
    `${gcp}TestAC48VerifyAccessNamesEachPermissionNotGranted`,
    `${gcp}TestAC48VerifyAccessWithEveryPermissionGrantedNamesNone`,
    `${gcp}TestAC48VerifyAccessRefusedByTheProjectGivesTheErrorAndNoKey`,
    `${gcp}TestAC48AKeyThatCannotBeUsedIsRefusedNamingTheFixAndHoldingNoKeyText`,
    `${gcp}TestAC48ARefusedSignInNamesNoKeyAssertionOrProviderMessage`,
    `${gcp}TestAC48CredentialsSourcesAreEnvOrEnvWithAPrefixAndNothingElse`,
    `${gcp}TestAC48ATestRunRefusesAnEndpointThatIsNotThisMachine`,
    `${gcp}TestAC49WithNoProjectInTheKeyOrTheConfigTheAccessCheckAndAttachSayWhatToSet`,
  ),
)

// @obligation AC-49
// @obligation SV-83
void test(
  'AC-49: deploy is by digest after the signature check with the etag and a polled operation, rollback moves traffic to the newest kept revision, and the jobs and SIGTERM use the shared jobrun package',
  goProof(
    `${gcp}TestAC49ADeployToCloudRunIsByDigestAfterTheSignatureCheckAndPollsTheOperationToTheEnd`,
    `${gcp}TestAC49ADeployPatchesWithTheEtagItReadAndRetriesWhenAnotherWriterWon`,
    `${gcp}TestAC49AChangeThatKeepsLosingGivesErrConflictAndOtherRefusalsPassThrough`,
    `${gcp}TestAC49AnOperationThatEndsWithAnErrorIsRefusedWithoutItsMessage`,
    `${gcp}TestAC49AnOperationWithNoNameOrAnErrorEndsTheCallRefusedWithoutItsMessage`,
    `${gcp}TestAC49ARollbackSendsTrafficToTheNewestKeptRevisionAndAFreshDeployTakesItBack`,
    `${gcp}TestAC49ARollbackWithNothingPinnedIsRefusedNamingTheWayBack`,
    `${gcp}TestAC49ARollbackToMovesTrafficToTheKeptDigestAndChangesNothingWhenItIsThere`,
    `${gcp}TestAC49ScalingSetsTheCopiesAndMemoryAndRefusesWhatItWillNotApply`,
    `${gcp}TestAC49ReadsThatTheServiceOrItsRevisionsRefuseGiveTheRefusalFromEveryMethodThatNeedsThem`,
    `${gcp}TestAC49AFailingPinnedLookupFailsTheDeployAndTheRollback`,
    `${gcp}TestAC49TheDueAndRunJobsRunTheGuardWithTheTimeoutsAndTheSocketAndFollowEachDeploy`,
    `${gcp}TestAC49TheDueJobIsTheSharedDueJobSoItsCommandLineAndCadenceAreTheSameAsAzures`,
    `${gcp}TestAC49InvokeStartsOneExecutionOfTheRunJobCarryingTheWake`,
    `${gcp}TestAC49EnsureChangesAJobInPlaceWithItsEtagAndCreatesOneThatIsMissing`,
    `${gcp}TestAC49AStopSignalMidStepOnTheRunJobSavesTheRunAndArmsOneContinueWakeThroughTheSharedJobrunPackage`,
    `${gcp}TestAC49TheTickIsOneCloudSchedulerJobEachMinuteThatRunsTheDueJobWithAnOAuthTokenForGoogleAPIs`,
    `${gcp}TestAC49ScheduleAndUnscheduleGoToTheHeldWakesWithTheCadenceKinds`,
    `${gcp}TestAC49AWakeTheDriverCannotHoldIsRefusedNamingWhy`,
  ),
)

// @obligation AC-50
// @obligation SV-84
void test(
  'AC-50: remove never deletes Cloud SQL or storage, Sleep and Wake are never automatic, estimates are labelled, and no key or token reaches an output',
  goProof(
    `${gcp}TestAC50RemoveStopsTheServiceAndTheTickDeletesNothingAndKeepsTheDatabaseAndImagesListed`,
    `${gcp}TestAC49SleepAndWakeSetTheDatabaseNeverAndAlwaysAndNothingElseDoesItAutomatically`,
    `${gcp}TestAC49EmergencyStopClosesTheServiceAndPausesTheTickAndWakeOpensThemAgain`,
    `${gcp}TestAC50EveryEstimateIsLabelledAnEstimateFromTheDatedTableWithNoBillingCall`,
    `${gcp}TestAC50NoKeyTokenOrAssertionReachesAnErrorARequestBodyOrAPrintedAuth`,
    `${gcp}TestAC50TheRegistryAuthLogsRedacted`,
    `${gcp}TestAC49TheRegistryLoginIsTheOAuthUserWithTheTokenInMemoryAndPrintsRedacted`,
    `${gcp}TestAC49HealthIsLiveWhenReadyNotDeployedWithNoRevisionFailedOrMissing`,
    `${gcp}TestAC49MetricsSumsTheRequestsOfTheLastHourAndReportsTheCapOnCopies`,
    `${gcp}TestAC49InventoryRefusesABadLocationAndGivesAnAPIRefusal`,
    `${gcp}TestAC49ADriverWithNoClockUsesTheSystemClockAndARevisionWithNoDigestHasNone`,
  ),
)
