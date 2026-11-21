import { egretProofsLater } from './egret-proofs-later.js'

/**
 * The rows of the table of proving tests in guard-acceptance-proofs.ts that the Egret framework change adds, as
 * package/TestName, merged into the rows of the same id there so the table stays equal to the @obligation tags.
 */
const egretProofs: Record<string, string[]> = {
  'AC-1': [
    'internal/drivers/TestDriverMatchesTheB28Table',
    'internal/stream/TestBroadcasterSeam',
    'internal/stream/TestReduceReplacesALargeBodyByItsReference',
  ],
  'AC-2': ['internal/drivers/TestNoCloudWordInTheContract'],
  'AC-3': ['internal/imagesig/TestVerifyCosignFixtures'],
  'AC-4': ['internal/server/TestMountAndFrontDoor'],
  'AC-21': [
    'internal/callers/TestEgretIsANamedIssuerKind',
    'internal/callers/egret/TestEgretSignInFlowAndExits',
  ],
  'AC-22': ['internal/callers/egret/TestExchangeRefusals'],
  'AC-23': ['internal/callers/egret/TestStatementAudienceAndSnapshot'],
  'AC-24': ['internal/callers/stepup/TestFreshnessFromAuthTimeNotSession'],
  'AC-25': ['internal/callers/stepup/TestWindowBoundaries'],
  'AC-26': ['internal/callers/stepup/TestAlwaysAskedKinds'],
  'AC-27': [
    'cmd/guard/framewire/TestStepUpGateKeepsChallengesInTheRunDatabase',
    'internal/callers/stepup/TestConfirmationBoundToOneAction',
    'internal/store/sqlstore/stepuptable/TestChallengesAreDurableAcrossReplicasAndRedeemOnce',
  ],
  'AC-28': [
    'cmd/guard/TestTheConsoleSignInCarriesTheStepUpGate',
    'cmd/guard/framewire/TestSignInGatesEveryConsole',
    'internal/server/TestEveryGuardedRouteUsesTheGate',
    'internal/server/TestMountedRoutesAreGuardedTheSameWay',
    'internal/server/guarded/TestEveryGuardTableRouteAsksAConsolePerson',
  ],
  'AC-29': [
    'internal/callers/console/TestGenericStepUpIsAFreshSignInBoundToTheChallenge',
    'internal/engine/answering/TestHighRiskUsesActionBoundChallenge',
    'internal/server/TestHighRiskAnswerAsksForAnActionBoundChallenge',
    'internal/server/guarded/TestAnswerStepUpBindsTheApprovalAndBody',
  ],
  'AC-30': [
    'internal/callers/TestAGenericIssuerKeepsItsKind',
    'internal/callers/console/TestGenericIssuerStillSignsIn',
  ],
  'AC-31': [
    'internal/callers/egret/TestAttackAttemptStartedInAnotherBrowser',
    'internal/callers/egret/TestAttackConfirmationReusedForAnotherAction',
    'internal/callers/egret/TestAttackExpiredStatement',
    'internal/callers/egret/TestAttackHostileScriptObtainingSession',
    'internal/callers/egret/TestAttackHostileScriptReadingPaneContent',
    'internal/callers/egret/TestAttackOldSignInAsFresh',
    'internal/callers/egret/TestAttackOtherCompany',
    'internal/callers/egret/TestAttackOtherEnvironment',
    'internal/callers/egret/TestAttackReplayedCode',
    'internal/callers/egret/TestAttackReplayedStatement',
  ],
  'AC-33': ['internal/server/TestPaneFramingCookiesAndOrigin'],
  'AC-35': [
    'internal/callers/stepup/TestConfirmationReplayFromAnotherTabRefused',
    'internal/server/TestGuardedRouteConfirmationReplayRefused',
  ],
  'AC-36': ['internal/server/TestStepUpPromptRestatesTheBoundAction'],
  'AC-40': [
    'internal/callers/console/TestSignInAuditRecordsNameWhoAndWhenWithoutSecrets',
    'internal/callers/stepup/TestAuditRecordsWithoutSecrets',
    'internal/peers/TestRetriedCallStartsNoSecondRun',
    'internal/server/guarded/TestOperatorKeyActionsAreAuditedByTheKeyName',
  ],
  'AC-41': [
    'internal/callers/console/TestEgretSessionSurvivesRestart',
    'internal/store/sqlstore/consoletable/TestEgretSessionAMRSurvivesRestartAndOldStoresMigrate',
  ],
  'AC-48': ['internal/egret/conformance/TestGoTypesMatchProtocolSchemas'],
  'AC-49': [
    'internal/egret/conformance/TestKitVerdicts',
    'internal/egret/conformance/TestRunnerRefusalClasses',
  ],
  'AC-52': ['internal/drivers/server/TestRemoveNeverDeletesData'],
  'AC-53': ['internal/drivers/server/TestDeployKeepsPinnedVersions'],
  'AC-54': ['internal/drivers/server/TestEstimateAlwaysLabelled'],
  'AC-55': [
    'cmd/deploy/TestDeployRefusesUnsignedAndWrongKey',
    'cmd/deploy/TestShippedTargetsAreServerAndAws',
  ],
  'AC-56': ['cmd/deploy/TestDeployRerunRollbackAndEstimate'],
  'AC-58': ['internal/drivers/server/TestServerDriverTimersAndControls'],
  'AC-59': [
    'cmd/deploy/TestDeployNeverShowsASecret',
    'internal/drivers/server/TestNoSecretInOutputs',
  ],
  'AC-60': ['internal/drivers/server/TestMigrateBeforeTrafficOlderImageReads'],
  'AC-63': ['internal/drivers/aws/emulator/TestB9aWakesFireWithProcessStopped'],
  'AC-64': [
    'internal/drivers/aws/frontdesk/TestDynamoFrontDeskConformance',
    'internal/drivers/aws/frontdesk/TestDynamoFrontDeskConformanceOnTheEmulator',
  ],
  'AC-67': ['internal/drivers/aws/TestEndpointMustBeLocalInTests'],
  'AC-69': [
    'internal/drivers/aws/driver/TestAwsDriverPassesDrivertest',
    'internal/drivers/aws/driver/TestAwsDriverPassesDrivertestOnTheEmulator',
  ],
  ...egretProofsLater,
}

/** The table with the rows of the Egret framework change merged into it, each id keeping its earlier tests first. */
export function withEgretProofs(table: Record<string, string[]>): Record<string, string[]> {
  const merged = { ...table }
  for (const [id, names] of Object.entries(egretProofs))
    merged[id] = [...(merged[id] ?? []), ...names]
  return merged
}
