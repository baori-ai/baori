import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// The unlock-egret criteria proved by Go tests, server pages and guard part (RL-07da): each test runs the Go tests that carry its id.

// @obligation UE-23
void test(
  'UE-23: observed state carries the road blocks and names no person',
  goProof(
    'internal/egret/observe/TestUE23ACountsFileThatDoesNotReadLeavesTheBlockOut',
    'internal/egret/observe/TestUE23AnUnboundPartLeavesItsBlockOut',
    'internal/egret/observe/TestUE23FixItMarkAndProgressBlocks',
    'internal/egret/observe/TestUE23NoEmailNumberOrNameIsSerialized',
    'internal/egret/observe/TestUE23ObservedStateCarriesEveryRoadBlock',
    'internal/egret/observe/TestUE23TestEnvsComeFromTheCountsFile',
  ),
)

// @obligation UE-24
void test(
  'UE-24: the server passkey verifies a valid ES256 assertion and refuses every other shape, and the server command prints its single-use enrol code',
  goProof(
    'cmd/connector/TestPasskeyCodeCommandPrintsASingleUseCodeForAPolicyPerson',
    'cmd/connector/TestUE24TheRoadStoresRefuseAnOriginThatIsNotHTTPSAndAFolderThatIsNotWritable',
    'cmd/connector/TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter',
    'cmd/connector/TestUE29TheRoadPartsReadThePolicyTheStateAndTheOrigin',
    'internal/egret/passkey/TestUE24ABadSignatureOrShapeIsRefused',
    'internal/egret/passkey/TestUE24AChallengeOlderThanTwoMinutesIsRefused',
    'internal/egret/passkey/TestUE24ACounterThatDoesNotRiseIsRefused',
    'internal/egret/passkey/TestUE24AMissingUserPresenceIsRefused',
    'internal/egret/passkey/TestUE24AMissingUserVerificationIsRefused',
    'internal/egret/passkey/TestUE24APersonOutsideThePolicyIsRefused',
    'internal/egret/passkey/TestUE24ASpentChallengeIsRefused',
    'internal/egret/passkey/TestUE24AValidAssertionGivesThePersonAndAuditsIt',
    'internal/egret/passkey/TestUE24AWrongOriginIsRefused',
    'internal/egret/passkey/TestUE24AWrongRPIDIsRefused',
    'internal/egret/passkey/TestUE24AnAuthenticatorThatDoesNotCountIsAccepted',
    'internal/egret/passkey/TestUE24AnEnrolCodeExpiresAtTenMinutes',
    'internal/egret/passkey/TestUE24AnEnrolCodeIsSingleUse',
    'internal/egret/passkey/TestUE24AnEnrolledPasskeyPassesTheSeamContract',
    'internal/egret/passkey/TestUE24AnUnregisteredCredentialIsRefused',
    'internal/egret/passkey/TestUE24AssertionOfReadsAPostedForm',
    'internal/egret/passkey/TestUE24EnrolRefusesABadRegistration',
    'internal/egret/passkey/TestUE24PastTheAttemptLimitTheRouteRefuses',
    'internal/egret/passkey/TestUE24TheAttestationReaderTakesOnlyNone',
    'internal/egret/passkey/TestUE24TheAuthenticatorDataReaderRefusesOtherShapes',
    'internal/egret/passkey/TestUE24TheCBORHeadsTakeOnlyDefiniteLengths',
    'internal/egret/passkey/TestUE24TheCOSEReaderTakesOnlyTheES256Shape',
    'internal/egret/passkey/TestUE24TheCOSEReaderTakesTheES256Key',
    'internal/egret/passkey/TestUE24TheChallengeRouteRefusesWhatItDoesNotKnow',
    'internal/egret/passkey/TestUE24TheEnrolPageRegistersAPasskeyWithACode',
    'internal/egret/passkey/TestUE24TheEnrolRouteRefusesABadForm',
  ),
)

// @obligation UE-25
void test(
  'UE-25: a production release waits for a Go live confirmation with a passkey and then runs',
  goProof(
    'cmd/connector/TestUE25AWaitingProductionUploadRunsOnceItIsConfirmed',
    'cmd/connector/TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter',
    'internal/egret/gate/TestUE25AConfirmationForAnotherEnvironmentDoesNotCount',
    'internal/egret/gate/TestUE25AOneByteChangeIsNotConfirmed',
    'internal/egret/gate/TestUE25APausedKeyIsRefusedBeforeTheGoLiveCheck',
    'internal/egret/gate/TestUE25TouchIDAloneWaitsForTheGoLiveConfirmation',
    'internal/egret/golive/TestUE25ACrossSiteFormWithoutAPasskeyChangesNothing',
    'internal/egret/golive/TestUE25AOneByteChangeAfterThePageLoadedIsRefused',
    'internal/egret/golive/TestUE25APasskeyConfirmationLetsTheReleaseGoLiveOnce',
    'internal/egret/golive/TestUE25RefusalsReadAsTheirOwnPages',
    'internal/egret/golive/TestUE25ThePageShowsTheHeldReleaseBoundToItsDigest',
    'internal/egret/golive/TestUE25TheStorePassesTheSeamContractAndSurvivesARestart',
  ),
)

// @obligation UE-26
void test(
  'UE-26: a widening policy is held until a person confirms it with a passkey',
  goProof(
    'cmd/connector/TestUE37AWideningPolicyIsHeldForAPasskeyOnTheWiredRoad',
    'internal/egret/policyapi/TestUE26AChangeThatDoesNotWidenTakesEffectAtOnce',
    'internal/egret/policyapi/TestUE26ANewerWideningReplacesTheWaitingOne',
    'internal/egret/policyapi/TestUE26AWideningPolicyWaitsForAPasskeyConfirmation',
    'internal/egret/policyapi/TestUE26ApplyChecksAgainstThePolicyInForce',
    'internal/egret/policyapi/TestUE26TheFirstPolicyIsExempt',
    'internal/egret/widening/TestUE26ACrossSiteFormOrAWrongBindingChangesNothing',
    'internal/egret/widening/TestUE26AnUnknownPeopleListCountsAsAWidening',
    'internal/egret/widening/TestUE26ConfirmingTakesTheWideningOnce',
    'internal/egret/widening/TestUE26LeavePendingChangesNothing',
    'internal/egret/widening/TestUE26OfReadsWhatAChangeWidens',
    'internal/egret/widening/TestUE26SettingALimitIsNotRaisingIt',
    'internal/egret/widening/TestUE26ThePageShowsCountsOpenlyAndNamesOnlyAfterAPasskey',
    'internal/egret/widening/TestUE26TheStorePassesTheSeamContractAndSurvivesARestart',
  ),
)

// @obligation UE-27
void test(
  'UE-27: the AI mark counts test-key releases and the diff is cut at 2,000 lines',
  goProof(
    'internal/egret/aimark/TestUE27ADiffOverTheLimitSaysItWasCut',
    'internal/egret/aimark/TestUE27AFileChangedPastTheEditLimitIsShownReplaced',
    'internal/egret/aimark/TestUE27BinaryAndHugeFilesAreListedWithNoLines',
    'internal/egret/aimark/TestUE27NoPersonSignedReleaseHasNoDiff',
    'internal/egret/aimark/TestUE27TheLineDiffIsTheShortestEditScript',
    'internal/egret/aimark/TestUE27TheLineDiffRebuildsBothSidesOfRandomFiles',
    'internal/egret/aimark/TestUE27TwoTestKeyReleasesAfterAPersonReadAsTwoByTheAI',
    'internal/egret/builder/TestUE27ABuildKeepsItsUnpackedSourceAsAPlainTar',
    'internal/egret/builder/TestUE27AnUnpackedSourceThatCannotBeKeptLeavesNone',
    'internal/egret/gate/TestUE27AdmittedSinceStartsAtTheLastPersonSignedRelease',
    'internal/egret/gate/TestUE27TheSignerKindOfAReleaseIsReadFromItsSigners',
    'internal/egret/golive/TestUE27ADiffOverTwoThousandLinesSaysHowManyMore',
    'internal/egret/golive/TestUE27SeeChangesShowsTheEscapedDiffAfterAPasskey',
    'internal/egret/golive/TestUE27TheMarkReadsAsASentence',
    'internal/egret/sources/TestUE27RetentionKeepsTheLastPersonSignedSourceWhileAIReleasesFollow',
  ),
)

// @obligation UE-28
void test(
  'UE-28: every server page carries the footer and refuses to be framed',
  goProof(
    'cmd/connector/TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter',
    'cmd/connector/TestUE37AWideningPolicyIsHeldForAPasskeyOnTheWiredRoad',
    'internal/egret/golive/TestUE25ThePageShowsTheHeldReleaseBoundToItsDigest',
    'internal/egret/pages/TestUE28EachPageScriptHasOneCopyHere',
    'internal/egret/passkey/TestUE24TheEnrolPageRegistersAPasskeyWithACode',
    'internal/egret/widening/TestUE26ThePageShowsCountsOpenlyAndNamesOnlyAfterAPasskey',
  ),
)

// @obligation UE-29
void test(
  'UE-29: the viewing link is single use, short-lived and accepted only from the pinned Egret origin',
  goProof(
    'cmd/connector/TestUE28EveryServerPageOnTheWiredRoadCarriesTheFooter',
    'cmd/connector/TestUE29TheRoadPartsReadThePolicyTheStateAndTheOrigin',
    'internal/egret/TestUE29StatementKeysAreACopyOfTheKeysInForce',
    'internal/egret/viewlink/TestUE29AHandlerMissingASeamAnswersNotSetUp',
    'internal/egret/viewlink/TestUE29ALinkInTheQueryIsRefusedBeforeAnyPasskeyCheck',
    'internal/egret/viewlink/TestUE29ALinkNotMadeByEgretForThisServerIsRefused',
    'internal/egret/viewlink/TestUE29ALinkOverSixtySecondsIsRefused',
    'internal/egret/viewlink/TestUE29ALinkWorksOnceAlsoAfterARestart',
    'internal/egret/viewlink/TestUE29APasskeyAnswerThatDoesNotReadIsRefused',
    'internal/egret/viewlink/TestUE29APasskeyNotRegisteredOrOfAnotherPersonIsRefused',
    'internal/egret/viewlink/TestUE29APersonOutsideTheCurrentPolicyIsRefused',
    'internal/egret/viewlink/TestUE29AViewThatCannotFinishIsAFailureNamingNoDetail',
    'internal/egret/viewlink/TestUE29AnEnvironmentWithNoDiffOrPeopleDocumentAnswersNothingNamed',
    'internal/egret/viewlink/TestUE29AnswersTheAIDiffForAChangesLink',
    'internal/egret/viewlink/TestUE29AnswersTheNamesToAPolicyPersonAndLogsTheView',
    'internal/egret/viewlink/TestUE29EachRefusalOfTheViewHasItsOwnPlainSentence',
    'internal/egret/viewlink/TestUE29SpentLinksAreKeptOnDiskUntilTheyExpire',
    'internal/egret/viewlink/TestUE29SpentLinksThatDoNotReadRefuseToOpen',
    'internal/egret/viewlink/TestUE29ThePageShellCarriesTheViewScriptUnchanged',
    'internal/egret/viewlink/TestUE29TheViewPageWaitsForEgretThroughTheShell',
    'internal/egret/viewlink/TestUE29TheViewScriptTakesTheLinkOnlyFromThePinnedEgretOrigin',
  ),
)

// @obligation UE-30
void test(
  'UE-30: a test environment delivers only to its people, listed domains and company members',
  goProof(
    'internal/testenv/TestRecipientsOfReadsToCcAndBcc',
    'internal/testenv/TestUE30AClosedFeedReachesNoNamedPersonDomainOrSystem',
    'internal/testenv/TestUE30AWholePublicWebmailDomainIsRefusedAndASingleAddressIsNot',
    'internal/testenv/TestUE30ListedSystemsMayBeCalledAndOthersMayNot',
    'internal/testenv/TestUE30ReachIsThePeopleDocumentListedDomainsAndMembers',
    'internal/testenv/TestUE30ReplacingThePeopleDocumentHoldsTheOldPersonAndNoDocumentHoldsEveryName',
    'internal/testenv/TestUE30ViewOfReadsTheReachOutOfAVerifiedFeed',
  ),
)

// @obligation UE-31
void test(
  'UE-31: held messages are encrypted, purged after 7 days and sent only to the person who asks',
  goProof(
    'cmd/guard/TestUE33AGuardWithATestEnvironmentWrapsItsMailAndRefusesHalfASetting',
    'cmd/guard/framewire/TestUE31PurgingRunsAtOnceAndThenEachHour',
    'cmd/guard/framewire/TestUE31SendItToMeInsteadSendsTheHeldMessageOnlyToThePerson',
    'cmd/guard/framewire/TestUE31SendItToMeRefusesWhatCannotBeSent',
    'internal/testenv/TestACountsFileThatCannotBeWrittenIsLoggedAndNeverRefusesAMessage',
    'internal/testenv/TestAHeldFileThatVanishedOrCannotBeReadIsRefused',
    'internal/testenv/TestAMessageWithNoRecipientIsHeldAndAFailingStoreOrCountsFileIsReported',
    'internal/testenv/TestStoreErrorsAreRefusedNotPanics',
    'internal/testenv/TestUE31AHeldMessageIsEncryptedAtRestAndOpensOnlyUnderTheSealingSecret',
    'internal/testenv/TestUE31HeldMessagesAreGroupedByDayAndDeletedAfterSevenDays',
    'internal/testenv/TestUE31OnlyCountsLeaveTheGuard',
    'internal/testenv/TestUE31SendItToMeDeliversOnlyToThePersonAndOnlyInsideTheReach',
  ),
)

// @obligation UE-32
void test(
  'UE-32: runs per day are capped with a warning at 80 percent and admit is asked before each run',
  goProof(
    'cmd/guard/TestUE33AGuardWithATestEnvironmentWrapsItsMailAndRefusesHalfASetting',
    'internal/engine/TestUE32AdmitIsAskedBeforeEachRunStarts',
    'internal/testenv/TestUE32ACeilingBelowAThousandCountsAndARestartKeepsTheDay',
    'internal/testenv/TestUE32RealCopySystemsKeepMetadataOnlyLogs',
    'internal/testenv/TestUE32TheCeilingWarnsAtEightyPercentAllowsTheThousandthAndPausesUntilMidnight',
  ),
)

// @obligation UE-33
void test(
  'UE-33: calls between agents come only from the verified policy feed',
  goProof(
    'cmd/guard/TestALiveGuardRefusesAgentToolsUntilCallsAreSetUp',
    'cmd/guard/TestUE33AGuardWithATestEnvironmentWrapsItsMailAndRefusesHalfASetting',
    'cmd/guard/framewire/TestUE33AFeedWithNoCallsAdmitsNoCall',
    'cmd/guard/framewire/TestUE33AProductionRuntimeIsLeftAloneAndAClosedFeedFailsClosed',
    'cmd/guard/framewire/TestUE33CallsComeOnlyFromTheVerifiedPolicyFeed',
    'cmd/guard/framewire/TestUE33TheFeedIsReadAgainOnlyWhenItChangedOrARefusedOneIsDueItsRetry',
    'cmd/guard/framewire/TestUE33TheReachCeilingAndFirstContactWrapOutboundDelivery',
    'cmd/guard/framewire/TestUE33TheWrapperAndTheSettingsHandleWhatIsNotSet',
    'internal/peers/TestAKeyOnlyEnvironmentNamesTheCalleeKeyAndAdmitsNothing',
    'internal/peers/TestClosingAnOpenListIsLogged',
    'internal/peers/TestFailClosedAndLastVerifiedList',
    'internal/peers/TestListConfig',
    'internal/peers/TestMayCallIsTheCallersOwnCheck',
    'internal/peers/TestSetKeepsOrderAndNamesOnlyListedKeys',
    'internal/peers/TestTheListReadsTheFeedBeforeEveryDecision',
    'internal/peers/TestUE33ACallWhoseCallerKeyIsNotAKeyAdmitsNothing',
  ),
)

// @obligation UE-34
void test(
  'UE-34: the counts file holds only counts and first contact is held until checked',
  goProof(
    'cmd/guard/framewire/TestUE34TheCountsFileHoldsOnlyCountsAndAnOpaqueConnection',
    'internal/egret/observe/TestUE23TestEnvsComeFromTheCountsFile',
    'internal/testenv/TestUE34ACheckedConnectionStaysCheckedAfterARestartAndCountsNameNoConnector',
    'internal/testenv/TestUE34TheFirstMessageOfANewConnectionIsHeldUntilAPersonChecksOne',
  ),
)

// @obligation UE-35
void test(
  'UE-35: the stand-in Egret sends only the statement and key rotation and deploy has no rollback flag',
  goProof(
    'cmd/deploy/TestDeployHasNoRollbackFlag',
    'cmd/deploy/TestDeployRerunAndEstimate',
    'cmd/standinegret/TestAStandInWithAKeyOtherThanP256StartsNothing',
    'cmd/standinegret/TestAnUnknownModeIsRefusedByTheDocuments',
    'cmd/standinegret/TestModeRefusesAnUnknownModeAndAnEmptyCapture',
    'cmd/standinegret/TestNoDocumentBeforeAModeAndNoStatementInNone',
    'cmd/standinegret/TestReplyCarriesOnlyTheStatementAndItsRotation',
    'cmd/standinegret/TestStandInEnrolsSyncsAndServesEachMode',
    'cmd/standinegret/TestStandInKeyRotationNamesTheStatementKeyOnly',
    'cmd/standinegret/TestStandInStatementFollowsTheTrimmedC9',
    'cmd/standinegret/TestStatementRefusesAFieldTheTrimmedC9NoLongerCarries',
  ),
)

// @obligation UE-37
void test(
  'UE-37: the real servePublic wiring mounts every road route with no nil seam and no fake',
  goProof(
    'cmd/connector/TestUE37APolicyOverItsPlanLimitIsRefusedOnTheWiredRoad',
    'cmd/connector/TestUE37ATeamOfTwoRemovalIsPausedOnTheWiredRoad',
    'cmd/connector/TestUE37AWideningPolicyIsHeldForAPasskeyOnTheWiredRoad',
    'cmd/connector/TestUE37RollbackAndTrustedRootRefuseWhatIsNotSignedOnTheWiredRoad',
    'cmd/connector/TestUE37TheRoadRunsThroughTheRealPublicWiringWithNoEgret',
    'cmd/connector/TestUE37TheServedWiringHasNoNilSeamAndNoFake',
  ),
)
