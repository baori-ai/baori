/**
 * The rows of the table of proving tests in guard-acceptance-proofs.ts that the Egret chain change adds (trust policy,
 * case, scrub, release, source and builder), as package/TestName, merged by withLaterChangeProofs.
 */
export const egretChainProofs: Record<string, string[]> = {
  'AC-1': ['internal/egret/policy/TestC10ChainKit'],
  'AC-2': [
    'internal/egret/policy/TestNamedChainRefusals',
    'internal/egret/policy/TestShapeRules',
    'internal/egret/policy/TestTestKeyMayNotMoveTheDates',
    'internal/egret/policy/TestTestKeyMayOnlyAddPeopleInsideAnApprovedDomain',
  ],
  'AC-3': [
    'internal/egret/policy/TestBreakGlass',
    'internal/egret/policyapi/TestBreakGlassOnTheServer',
  ],
  'AC-4': ['internal/egret/policyapi/TestUnknownPolicyRefused'],
  'AC-5': ['internal/egret/policyapi/TestOutsideSignerRefusedBeforeStore'],
  'AC-6': ['internal/egret/policy/TestRemovalNeedsTwo'],
  'AC-7': [
    'internal/egret/policy/TestObservedCanary',
    'internal/egret/policyapi/TestObservedCanary',
  ],
  'AC-8': [
    'internal/egret/TestEnrolmentCheckedByMachine',
    'internal/egret/policyapi/TestFirstPolicyCheckedByMachine',
  ],
  'AC-18': ['internal/egret/sources/TestTestScopeKeyOnlyOnATestEnvironment'],
  'AC-19': [
    'internal/egret/builder/TestRemoveBuildAfterARestart',
    'internal/egret/sources/TestRetentionKeepsAllOfStagingAndDropsOldTestBuilds',
    'internal/egret/sources/TestRetentionKeepsTheServingRelease',
  ],
  'AC-25': ['internal/egret/policyapi/TestCIIdentityNeverSendsAPolicy'],
  'AC-27': [
    'internal/egret/builder/TestFailedRecordKeepsTheServingImage',
    'internal/egret/builder/TestRemoveBuildKeepsAnImageAContainerRuns',
    'internal/egret/builder/TestTamperedRecordsAreSkipped',
    'internal/egret/builder/TestTestCopyLeavesAnImageAContainerRuns',
    'internal/egret/builder/TestTestCopyNeverRemovesAnImageProductionShares',
    'internal/egret/engine/TestImagesAreTaggedAndNeverForcedOut',
  ],
  'AC-28': [
    'internal/egret/builder/TestCanaryInDisguiseIsCaught',
    'internal/egret/builder/TestProxyRunsInTheSandboxRuntime',
  ],
  'AC-29': ['internal/egret/builder/TestRuntimeThatLandsOnTheHostKernelIsRefused'],
  'AC-33': [
    'internal/egret/builder/TestVerifyNeverTrustsWhatTheBuildWrote',
    'internal/egret/builder/TestVerifyRerunsTheMadeUpCopiesWithNoNetwork',
  ],
  'AC-34': [
    'internal/contract/TestTheEgretChainContractsAreCheckedInGo',
    'internal/dsse/TestBundleRefusalsKeepTheDSSECodes',
    'internal/dsse/TestBundlesOfTheTypeScriptChainKitVerify',
    'internal/dsse/TestTwoSignerBundleVerifiesBothKeys',
    'internal/dsse/TestWrongPayloadTypeIsRefusedBeforeThePayload',
  ],
  'AC-46': ['internal/egret/policyapi/TestDigestAndRepeat'],
  'AC-47': ['internal/egret/policyapi/TestNoRollbackNoFork'],
  'AC-48': [
    'internal/dsse/TestHeaderLimitCarriesTheLargestBundle',
    'internal/egret/policyapi/TestRouteRefusesBeforeStoring',
    'internal/egret/policyapi/TestSeventhUploadInAMinuteRefused',
    'internal/egret/sources/TestChunkedBodyPastTheDeclaredSizeIsRefused',
    'internal/egret/sources/TestHeaderCapFitsTheLargestBundle',
    'internal/egret/sources/TestLargestBundleReachesTheHandler',
    'internal/egret/sources/TestOneSignerIsLimitedAfterVerification',
    'internal/egret/sources/TestUploadRefusedWhenTheStateVolumeIsShort',
  ],
  'AC-49': [
    'internal/egret/sources/TestOrphanBundleSweptAtStart',
    'internal/egret/sources/TestSlowBodyIsCutOff',
  ],
  'AC-51': ['internal/dsse/TestDistinctKeysOnly'],
  'AC-52': ['internal/egret/policy/TestExpiryAndRemovedKey', 'internal/egret/policy/TestWriteOnce'],
  'AC-55': ['internal/egret/builder/TestWholeBuildIsTimed'],
  'AC-56': ['internal/egret/engine/TestSandboxLogsAreCappedOnTheHost'],
  'AC-57': [
    'internal/egret/builder/TestEngineDiskBelowTheFloorFailsTheBuild',
    'internal/egret/builder/TestScratchIsPerRelease',
    'internal/egret/builder/TestScratchWatchFailsClosed',
  ],
  'AC-58': [
    'internal/egret/builder/TestJoinedBuildRecordsEveryRelease',
    'internal/egret/builder/TestJoinedCallerOutlivesTheFirstCaller',
    'internal/egret/builder/TestVerifyStopsAtTheTimeLimitAndWithItsContext',
  ],
  'AC-63': ['internal/egret/policy/TestAuditRecords'],
  'AC-73': ['internal/egret/sources/TestConcurrentWritesOfOneDigestKeepBoth'],
}
