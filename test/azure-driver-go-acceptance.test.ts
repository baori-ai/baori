// The Azure driver of the B28 contract (change 01M8HT3D7RWRDKE506V8H6E9JV, workstream W7): Container Apps on the
// Consumption plan, Container Apps jobs for long runs and wakes, Azure Database for PostgreSQL Flexible Server,
// Azure Container Registry Basic, all over plain HTTPS through drivers/rest, proven by the Go tests named below on an
// httptest fake of the documented ARM shapes.
// @obligation AC-40
// @obligation AC-41
// @obligation AC-42
// @obligation AC-43
// @obligation AC-44
// @obligation AC-45
// @obligation SV-70
// @obligation SV-71
// @obligation SV-72
// @obligation SV-73
// @obligation SV-74
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const azure = 'internal/drivers/azure/'

// @obligation AC-40
// @obligation SV-70
void test('AC-40: docs/drivers/azure.md answers every capability question with dated sources and the standing cost', async () => {
  const doc = await readFile(join(root, 'docs/drivers/azure.md'), 'utf8')
  const server = await readFile(join(root, 'docs/drivers/server.md'), 'utf8')
  const asked = [...server.matchAll(/^### (.+)$/gm)].map((match) => match[1] ?? '').slice(0, 10)
  assert.equal(asked.length, 10)
  for (const heading of asked)
    assert.ok(doc.includes(`### ${heading}`), `azure.md lacks ### ${heading}`)
  assert.match(doc, /^## Sources$/m)
  assert.ok(
    (doc.match(/read 28 November 2026/g) ?? []).length >= 8,
    'every source carries the date it was read',
  )
  assert.match(doc, /standing monthly cost/i)
  assert.match(doc, /least-privilege custom role/)
  assert.match(doc, /keyless/i)
})

// @obligation AC-41
// @obligation SV-71
void test(
  'AC-41: the Azure driver passes drivertest.Run unchanged on the ARM fake, attaches one tagged set, and creates the one repeating due job',
  goProof(
    `${azure}TestAC41AnOperationThatKeepsAnswering202IsPolledAfterItsRetryAfterAndNeverSlept`,
    `${azure}TestAC41TheAzureDriverPassesTheSharedSuiteUnchangedOnTheArmFake`,
    `${azure}TestAC41AttachingAnEnvironmentMakesOneOfEachTaggedResourceAndRunningItAgainMakesNoMore`,
    `${azure}TestAC41TheAppIsOnTheConsumptionPlanInMultipleRevisionModeWithTheSmallestDatabase`,
    `${azure}TestAC41AnAttachWithNoBaseImageIsRefusedNamingTheSetting`,
    `${azure}TestAC41AReferenceThatIsNotThisDriversIsRefused`,
    `${azure}TestAC41ADriverWithNoSecretMakersOrClockMakesItsOwnRandomSecretsAndAttachesOnTheSystemClock`,
    `${azure}TestAC41ASettingTheRuntimeNeedsIsAddedOnAttachAndABuiltInSettingIsNeverOverridden`,
    `${azure}TestAC41EveryMethodRefusesAReferenceItDidNotAttach`,
    `${azure}TestAC41ASecretMakerThatFailsStopsTheAttachBeforeTheDatabaseIsMade`,
    `${azure}TestAC41AttachCreatesOnlyTheOneRepeatingDueJobEveryMinuteAndTheRunJob`,
    `${azure}TestAC41ScheduleGivesOnceAndRepeatingWakesToTheHeldWakesSchedulerAndCreatesNoJob`,
    `${azure}TestAC41UnscheduleCancelsTheWakeInTheHeldWakesScheduler`,
    `${azure}TestAC41ABadRepeatOrKindIsRefusedAndNoHeldSchedulerSaysNotSupported`,
    `${azure}TestAC41ADeployPointsBothJobsAtTheNewImage`,
    `${azure}TestAC41EnsureUpdatesTheDueAndRunJobsInPlaceKeepingTheirSecrets`,
  ),
)

// @obligation AC-42
// @obligation SV-72
void test(
  'AC-42: VerifyAccess evaluates actions and notActions wildcards and names each missing action',
  goProof(
    `${azure}TestAC42ARoleOfExactlyTheNeededActionsLacksNothingAndGrantsNothingExtra`,
    `${azure}TestAC42ContributorWildcardsAndNotActionsNameTheRoleAssignmentWriteAndTheRegistryDataMissing`,
    `${azure}TestAC42AnOwnerGrantOfEveryActionLacksOnlyTheDataActionsAndIsReportedAsExtra`,
    `${azure}TestAC42WildcardsInTheMiddleAndAtTheStartMatchAndANotActionOnlyCancelsItsOwnEntry`,
    `${azure}TestAC42PermissionsOnASecondPageCountToo`,
    `${azure}TestAC42CredentialsThatCannotSignInOrAreNotSetAreRefusedWithoutNamingTheirValues`,
    `${azure}TestAC42ActionPatternsWithStarsOnlyMatchWhenEveryFixedPartIsFoundInOrder`,
  ),
)

// @obligation AC-43
// @obligation SV-73
void test(
  'AC-43: deploy is by digest after the signature check with If-Match, rollback moves traffic to the newest kept revision, pinned revisions are kept',
  goProof(
    `${azure}TestAC43ADeployPatchesTheImageByDigestWithTheEtagItReadAndSendsAllTrafficToTheNewRevision`,
    `${azure}TestAC43AnUnsignedOrWrongKeyImageIsRefusedBeforeAnyWriteToTheApp`,
    `${azure}TestAC43ADeployThatLosesTheRaceToAnotherDeployFailsLoudlyAndChangesNothing`,
    `${azure}TestAC43ARollbackMovesTrafficToTheNewestPinnedRevisionWithTheEtagAndDeletesNothing`,
    `${azure}TestAC43ARollbackWithNothingPinnedIsRefusedNamingTheRecovery`,
    `${azure}TestAC43ADeployKeepsAPinnedRevisionRunnableAndDeactivatesTheOthersWithoutDeletingAny`,
    `${azure}TestAC43RollbackToActivatesADeactivatedRevisionByDigestAndAnUnheldDigestIsRefused`,
    `${azure}TestAC43ScalingSetsTheMostAndFewestReplicasAndTheMemoryOnTheServingImage`,
    `${azure}TestAC43ScalingAnAppWhoseTemplateHasNoContainerOrScaleStillSetsTheScale`,
    `${azure}TestAC43AFrontDoorOnARevisionTheAppNoLongerListsReadsAsNoDigest`,
  ),
)

/** The Go tests of the run job and the SIGTERM wake, named once and prefixed with the package. */
const stopProofs = [
  'InvokeStartsOneRunJobExecutionCarryingTheWake',
  'ASigtermMidStepArmsExactlyOneContinueWakeAndNoStepResultIsLost',
  'AStepThatEndsFirstArmsNothingAndAStepErrorIsReturned',
  'AStopThatCannotArmTheWakeReportsItAfterTheStepSavedItsResult',
].map((name) => `${azure}TestAC44${name}`)

// @obligation AC-44
// @obligation SV-73
void test(
  'AC-44: a SIGTERM mid-step arms exactly one continue wake and loses no step result',
  goProof(...stopProofs),
)

// @obligation AC-45
// @obligation SV-74
void test(
  'AC-45: remove never deletes data, estimates are labelled, and no token or secret reaches an output, error, state or release file',
  goProof(
    `${azure}TestAC45TheClientSecretTravelsOnlyInTheTokenRequestAndTheBearerTokenOnlyInTheHeader`,
    `${azure}TestAC45AnAppSecretIsOnlyWrittenOnceAndNeverReadBackIntoTheStoredGetAnswers`,
    `${azure}TestAC45ASignInThatIsRefusedNamesNeitherTheSecretNorTheTokenInItsError`,
    `${azure}TestAC45NoClientSecretSetNamesTheKeysMissingAndNoValue`,
    `${azure}TestAC45TheRegistryLoginIsHeldInMemoryRedactedAndNeverAWrittenFile`,
    `${azure}TestAC45ARegistryThatGivesNoTokenOrALocationThatIsNotOursIsRefused`,
    `${azure}TestAC45RemoveRefusesWhileARunPinsAnImageAndNeverDeletesTheDatabaseOrTheRegistry`,
    `${azure}TestAC45EveryEstimateIsLabelledAndTheStandingCostIsTheDatabaseStorageAndRegistryAlone`,
    `${azure}TestAC45WakeStartsAndSleepStopsTheDatabaseServerAndAServerAlreadyRunningCountsAsWoken`,
    `${azure}TestAC45PauseAndStopSayNotSupportedAndEmergencyStopDeactivatesEveryRevisionAndParksTheDueJob`,
    `${azure}TestAC45HealthReadsTheAppWithoutStartingAnythingAndSaysWhenItIsFailedOrGone`,
    `${azure}TestAC45MetricsReadTheRevisionsAndTheScaleAndRefuseAReferenceThatIsNotOurs`,
    `${azure}TestAC45ADriverWithNoEndpointSettingReachesForTheRealHostsAndATestRunRefusesThemNamingTheSetting`,
    `${azure}TestAC45EveryCallAzureRefusesIsReportedAndNoSecretOrTokenIsInTheError`,
    `${azure}TestAC45ALocationStepAzureRefusesStopsTheCreateAndNamesNoSecret`,
    `${azure}TestAC45AnAnswerThatIsNotJSONIsRefusedWithoutEchoingIt`,
    `${azure}TestAC45APinsLookupThatFailsStopsDeployRollbackAndRemove`,
  ),
)
