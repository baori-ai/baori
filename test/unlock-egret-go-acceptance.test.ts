import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// The unlock-egret criteria proved by Go tests (RL-07da): each test runs the Go tests that carry its id.

// @obligation UE-01
void test(
  'UE-01: the road answers through the real wiring with every contract at 1.0.0',
  goProof('cmd/connector/TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret'),
)

// @obligation UE-03
void test(
  'UE-03: a policy whose calls name an environment outside it, or that runs above its plan, is refused in Go',
  goProof(
    'internal/contract/TestCallsMustNameEnvironmentsOfThePolicyOnce',
    'internal/contract/TestNoEnvironmentRunsAboveThePlan',
  ),
)

// @obligation UE-04
void test(
  'UE-04: the payload types match the shared list and a fresh statement with an expired sign-in is refused',
  goProof(
    'internal/dsse/TestPayloadTypesEqualCommonJSON',
    'internal/egret/apply/TestAc60AnExpiredSignInInAFreshStatementIsRefused',
  ),
)

// @obligation UE-06
void test(
  'UE-06: the road schemas check in Go against their embedded copies',
  goProof('internal/contract/TestTheRoadSchemasCheckInGo'),
)

// @obligation UE-07
void test(
  'UE-07: every seam compiles with its fake, the fakes pass the shared contract tests and the road blocks keep their shape',
  goProof(
    'internal/egret/TestUE07AStatementOutOfItsShapeIsRefused',
    'internal/egret/TestUE07RoadBlocksOutOfShapeAreRefused',
    'internal/egret/TestUE07RoadBlocksValidateAgainstObservedState',
    'internal/egret/TestUE07TheEgretStatementReadsItsSample',
    'internal/egret/chain/TestUE07EnvironmentPathIsChecked',
    'internal/egret/chain/TestUE07EveryRouteIsFrozen',
    'internal/egret/chain/TestUE07RoadCodesAreFrozen',
    'internal/egret/chain/TestUE07RoadRoutesEqualTheSchemas',
    'internal/egret/gate/TestUE07AdmittedCarriesItsSignerKind',
    'internal/egret/gate/TestUE07ProductionChecksRunInTheFrozenOrder',
    'internal/egret/pages/TestUE07AScriptIsAStaticFileNamedByItsHash',
    'internal/egret/pages/TestUE07AssetsServeTheShellFiles',
    'internal/egret/pages/TestUE07EveryPageRendersThroughTheShell',
    'internal/egret/pages/TestUE07PagesUseTheStandardLibraryAndTokensOnly',
    'internal/egret/policy/TestUE07ANewPeopleDocumentThatAddsPeopleIsAWidening',
    'internal/egret/policy/TestUE07ReachPeopleAreCountedFromThePeopleDocument',
    'internal/egret/policy/TestUE07TheTestKeyMayOnlyMoveThePeopleDocument',
    'internal/egret/policyapi/TestUE07PolicySignersRefusesWhatThePolicyDoesNotSign',
    'internal/egret/policyapi/TestUE07PolicySignersVerifiesUnderThePolicyInForce',
    'internal/egret/policyfeed/TestUE07AFeedThatCannotBeWrittenIsAnError',
    'internal/egret/policyfeed/TestUE07AFeedThatDoesNotVerifyIsRefused',
    'internal/egret/policyfeed/TestUE07AFileNotPrivateIsRefused',
    'internal/egret/policyfeed/TestUE07AFileOfAnotherUIDIsRefused',
    'internal/egret/policyfeed/TestUE07CountsRoundTripAndKeepTheirShape',
    'internal/egret/policyfeed/TestUE07LoadLogsTheAcceptedDigestAndFailsClosed',
    'internal/egret/policyfeed/TestUE07PeopleOfAnotherEnvironmentAreRefused',
    'internal/egret/policyfeed/TestUE07TheFeedRoundTripsAtMode0600',
    'internal/egret/seams/TestUE07EveryFakePassesItsSeamContract',
    'internal/egret/seams/TestUE07FakeEdges',
    'internal/egret/seams/TestUE07ObservedSourcesFillEveryBlock',
    'internal/egret/seams/TestUE07RunnerAndSignerFakes',
    'internal/egret/seams/seamstest/TestUE07ContractTestsPassOverTheFakes',
    'internal/egret/seams/seamstest/TestUE07ExpectFailsTheTest',
  ),
)

// @obligation UE-12
void test(
  'UE-12: a laptop-signed desired state runs on staging with no Egret, and a refused one never reaches the executor',
  goProof(
    'cmd/connector/TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret',
    'internal/egret/apply/TestUE12ARefusedRunNeverReachesTheExecutor',
    'internal/egret/apply/TestUE12ARoadDesiredStateRunsWithNoEgret',
    'internal/egret/road/TestUE12ABadDesiredBodyIsRefused',
    'internal/egret/road/TestUE12ADesiredStateIsRefusedBeforeItIsStored',
    'internal/egret/road/TestUE12ADesiredStateOnTheRoadRunsOnStaging',
    'internal/egret/road/TestUE12TheRunnerOutcomeIsAnswered',
  ),
)

// @obligation UE-13
void test(
  'UE-13: a trusted root is checked before it is in force and a desired state runs only under the root in force',
  goProof(
    'cmd/connector/TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad',
    'internal/egret/apply/TestUE13ADesiredStateRunsOnlyUnderTheRootInForce',
    'internal/egret/road/TestUE13ABadRootUploadIsRefused',
    'internal/egret/road/TestUE13ATrustedRootIsCheckedBeforeItIsInForce',
  ),
)

// @obligation UE-14
void test(
  'UE-14: a sync reply with a removed field is refused, and the statement and its key rotation follow the trimmed C9',
  goProof(
    'internal/egret/TestUE14AReplyWithARemovedFieldIsRefused',
    'internal/egret/TestUE14AStatementVerifiesUnderTheKeyOfItsTime',
    'internal/egret/TestUE14RotationNeedsTheStatementKey',
    'internal/egret/TestUE14RotationRefusesBadWindowKeyOrUse',
    'internal/egret/apply/TestUE14AKeyRotationForAnotherKeyIsRefused',
    'internal/egret/apply/TestUE14ALostRotationIsRecoveredAndOldStatementsStillVerify',
    'internal/egret/apply/TestUE14AReplyWithARemovedFieldIsCounted',
    'internal/egret/apply/TestUE14AStatementIsRecordedAndChangesNothingThatRuns',
    'internal/egret/apply/TestUE14AStatementUnderAnotherKeyOrOldInTheLogIsRefused',
    'internal/egret/apply/TestUE14AnOlderOrExpiredStatementIsRefusedAndCountedOnce',
    'internal/egret/conformance/TestUE14TheEgretStatementMatchesItsSchema',
  ),
)

// @obligation UE-15
void test(
  'UE-15: a people document is stored write-once by digest and one outside the policy is refused',
  goProof(
    'cmd/connector/TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret',
    'internal/egret/road/TestUE15APeopleDocumentIsStoredByDigest',
    'internal/egret/road/TestUE15APeopleDocumentOutsideThePolicyIsRefused',
    'internal/egret/road/TestUE15PeopleFilesAreWriteOnceByDigest',
  ),
)

// @obligation UE-16
void test(
  'UE-16: a person-signed rollback reruns an earlier approved release and a rollback outside the rules is refused',
  goProof(
    'cmd/connector/TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad',
    'internal/egret/apply/TestUE16ARollbackRerunsAKeptReleaseWithNoGate',
    'internal/egret/apply/TestUE16TheKeptReleasesAreTheApprovedOnesNewestFirst',
    'internal/egret/road/TestUE16ABadRollbackBodyIsRefused',
    'internal/egret/road/TestUE16APersonSignedRollbackRunsAnEarlierApprovedRelease',
    'internal/egret/road/TestUE16ARollbackOutsideTheRulesIsRefused',
  ),
)

// @obligation UE-18
void test(
  'UE-18: the approved releases a rollback picks from are listed newest first',
  goProof('internal/egret/road/TestUE16TheApprovedReleasesAreListed'),
)

// @obligation UE-19
void test(
  'UE-19: every road reply names the policy in force',
  goProof('internal/egret/chain/TestUE19EveryRoadReplyNamesThePolicyInForce'),
)

// @obligation UE-20
void test(
  'UE-20: a policy or desired state over the plan limit is refused',
  goProof(
    'cmd/connector/TestUE37APolicyOverItsPlanLimitIsRefusedOnTheWiredRoad',
    'internal/egret/gate/TestUE20CheckLimitsRefusesBeyondMaxEnvironments',
    'internal/egret/gate/TestUE20TheGateRefusesProductionOverThePlan',
    'internal/egret/policy/TestUE20PlanLimitsRefuseAFourthEnvironmentUnderMaxThree',
    'internal/egret/policy/TestUE20TheSentenceTakesItsNumberFromThePolicy',
    'internal/egret/road/TestUE12ADesiredStateBeyondThePlanLimitIsRefused',
  ),
)

// @obligation UE-21
void test(
  'UE-21: a team-of-two removal is paused for 72 hours and only the remover can cancel it',
  goProof(
    'cmd/connector/TestUE37ATeamOfTwoRemovalIsPausedOnTheWiredRoad',
    'internal/egret/gate/TestUE21APausedKeyIsRefusedForProductionAtOnce',
    'internal/egret/gate/TestUE21KindOfNamesWhoSigned',
    'internal/egret/gate/TestUE21ThePausedKeysSeamMayFail',
    'internal/egret/policy/TestUE21ABothPeopleRemovalIsNotPaused',
    'internal/egret/policy/TestUE21ACancelMustRestoreTheKeys',
    'internal/egret/policy/TestUE21ACancelNeedsAPolicy',
    'internal/egret/policy/TestUE21ADamagedRemovalRecordFailsLoudly',
    'internal/egret/policy/TestUE21ALateCancelIsRefused',
    'internal/egret/policy/TestUE21APolicyTheRouteAppendedStartsThePause',
    'internal/egret/policy/TestUE21ARecordThatCannotBeWrittenFailsTheOffer',
    'internal/egret/policy/TestUE21EveryKeyHolderGetsANotice',
    'internal/egret/policy/TestUE21NobodyCanShortenThePause',
    'internal/egret/policy/TestUE21OnlyTheRemoverCancelsWithinThePause',
    'internal/egret/policy/TestUE21TeamOfTwoRemovalPausesTheRemovedKey',
    'internal/egret/policy/TestUE21ThePauseCountsPeopleNotKeys',
    'internal/egret/policy/TestUE21ThePauseEndsAfter72HoursOnTheInjectedClock',
    'internal/egret/policy/TestUE21ThreePeopleKeepTwoDifferentPeople',
  ),
)

// @obligation UE-22
void test(
  'UE-22: failed tries are counted per environment, survive a restart and reset on a live success',
  goProof(
    'cmd/connector/TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret',
    'internal/egret/apply/TestUE12AFailedTryIsCountedOutsideProduction',
    'internal/egret/fixit/TestUE22ACountsFileThatStopsReadingFailsEveryCall',
    'internal/egret/fixit/TestUE22ATornDirectoryFailsTheWrite',
    'internal/egret/fixit/TestUE22AnUnknownNameIsNotFoundAndAFailingCounterIsAnError',
    'internal/egret/fixit/TestUE22AnUnwritableFolderFailsLoudly',
    'internal/egret/fixit/TestUE22BadNamesAreRefused',
    'internal/egret/fixit/TestUE22FailedTriesRiseAndResetOnLive',
    'internal/egret/fixit/TestUE22FilesThatDoNotReadAreRefused',
    'internal/egret/fixit/TestUE22RecordCountsFailuresAndResetsOnLive',
    'internal/egret/fixit/TestUE22RegisterMountsTheRoute',
    'internal/egret/fixit/TestUE22RowsAreTheObservedBlock',
    'internal/egret/fixit/TestUE22RowsStopAtTheContractLimit',
    'internal/egret/fixit/TestUE22TheCounterPassesTheSeamContract',
    'internal/egret/fixit/TestUE22ThePerCallerLimiterRefusesExtraCalls',
    'internal/egret/fixit/TestUE22TheRouteAnswersTheCountAlone',
  ),
)
