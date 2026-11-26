import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// @obligation AC-1
void test(
  'AC-1: the C10 chain kit gives every policy and break glass case its verdict in Go',
  goProof('internal/egret/policy/TestC10ChainKit'),
)

// @obligation AC-2
void test(
  'AC-2: outside key, skipped sequence, widening with one signature, strict key without presence, CI identity by name and a test key moving the dates are each refused with a named code',
  goProof(
    'internal/egret/policy/TestNamedChainRefusals',
    'internal/egret/policy/TestTestKeyMayOnlyAddPeopleInsideAnApprovedDomain',
    'internal/egret/policy/TestTestKeyMayNotMoveTheDates',
  ),
)

// @obligation AC-3
void test(
  'AC-3: break glass continues the chain, holds production 72 hours and runs only on the server',
  goProof(
    'internal/egret/policy/TestBreakGlass',
    'internal/egret/policyapi/TestBreakGlassOnTheServer',
    'cmd/connector/TestBreakGlassRunsOnTheServer',
  ),
)

// @obligation AC-4
void test(
  'AC-4: a desired state naming a policy the server lacks is refused with policy-unknown',
  goProof(
    'internal/egret/policyapi/TestUnknownPolicyRefused',
    'cmd/connector/TestWiredChainHoldsThePipelineToThePolicy',
  ),
)

// @obligation AC-5
void test(
  'AC-5: a policy PUT signed outside the current policy is refused before it is stored',
  goProof(
    'internal/egret/policyapi/TestOutsideSignerRefusedBeforeStore',
    'cmd/connector/TestWiredChainRefusesAnOutsideSignerBeforeStoring',
  ),
)

// @obligation AC-6
void test(
  "AC-6: removing another person's strict key needs two people",
  goProof('internal/egret/policy/TestRemovalNeedsTwo'),
)

// @obligation AC-7
void test(
  'AC-7: observed state carries the policy digest, sequence and counts and no reach value',
  goProof(
    'internal/egret/policy/TestObservedCanary',
    'internal/egret/policyapi/TestObservedCanary',
  ),
)

// @obligation AC-8
void test(
  'AC-8: the first policy and the enrolment are checked by machine, with no confirmation by eye',
  goProof(
    'internal/egret/TestEnrolmentCheckedByMachine',
    'internal/egret/TestMachineEnrolmentEdges',
    'internal/egret/policyapi/TestFirstPolicyCheckedByMachine',
  ),
)

// @obligation AC-17
void test(
  'AC-17: a signed source upload is stored once and a repeat is a no-op',
  goProof('internal/egret/sources/TestSignedUploadIdempotent'),
)

// @obligation AC-18
void test(
  'AC-18: an upload not signed under the policy is refused before anything is written',
  goProof('internal/egret/sources/TestRefusedBeforeWriting'),
)

// @obligation AC-19
void test(
  'AC-19: retention keeps the last five production releases and staging, and removes the builds of the rest',
  goProof(
    'internal/egret/sources/TestRetentionKeepsFivePlusStaging',
    'internal/egret/builder/TestRemoveBuildRemovesTheImageOfAReleaseOnce',
    'internal/egret/builder/TestRemoveBuildAfterARestart',
    'internal/egret/builder/TestBuildRecordsFailClosed',
  ),
)

// @obligation AC-25
void test(
  'AC-25: a CI identity never sends a policy to the server',
  goProof('internal/egret/policyapi/TestCIIdentityNeverSendsAPolicy'),
)

// @obligation AC-27
void test(
  'AC-27: a server build has the same layout as the B26 image and a failed build keeps the previous one',
  goProof(
    'internal/egret/builder/TestSameLayoutAsB26',
    'internal/egret/builder/TestFailedBuildKeepsPrevious',
  ),
)

// @obligation AC-28
void test(
  'AC-28: a build reaches only the registry, and canaries and a foreign host fail it',
  goProof(
    'internal/egret/builder/TestOnlyRegistry',
    'internal/egret/builder/TestCanariesFailTheBuild',
    'internal/egret/builder/TestForeignHostFailsNamingTheHost',
    'internal/egret/builder/TestBuilderNamesTheProxyByAddress',
    'internal/egret/engine/TestAddressReadsTheContainerOnTheNetwork',
  ),
)

// @obligation AC-29
void test(
  'AC-29: the builder fails closed without its sandbox runtime and runs two builds at once',
  goProof('internal/egret/builder/TestFailClosedAndTwoSlots'),
)

// @obligation AC-30
void test(
  'AC-30: a staging release outside the policy, for another environment or with a projection that differs is refused and counted',
  goProof(
    'internal/egret/gate/TestC10ReleaseAndApprovalKit',
    'internal/egret/gate/TestStagingRefusals',
    'internal/egret/gate/TestKeylessCICountsBesideAKey',
    'internal/egret/gate/TestCISignaturesCountForTheirScope',
    'internal/egret/gate/TestOlderPolicyCannotRestoreTrust',
    'internal/egret/gate/TestReleaseDocumentAndChainLink',
    'internal/egret/gate/TestDesiredAndReleaseNameOnePolicy',
    'cmd/connector/TestChainStaysOnOnceAPolicyWasHeld',
    'cmd/connector/TestDesiredStateLetThroughBeforeThePolicyIsTriedAgain',
  ),
)

// @obligation AC-31
void test(
  'AC-31: production refuses a replayed, expired or uncosigned approval and applies a train in order',
  goProof(
    'internal/egret/gate/TestProductionRefusalsAndTrain',
    'internal/egret/gate/TestProductionNeedsPresenceKeysAndNoHold',
    'internal/egret/gate/TestLedgerSurvivesARestart',
    'internal/egret/gate/TestStagingSignerMustHaveVerified',
    'internal/egret/gate/TestHoldAndApprovalRefusalsArePassing',
    'internal/egret/gate/TestLatchedLedgerKeepsTheChainOn',
    'internal/egret/gate/TestLatchThatCannotWriteRefuses',
    'internal/egret/apply/TestHoldAndMissingApprovalAreTriedAgain',
  ),
)

// @obligation AC-32
void test(
  "AC-32: with the two-person rule on, an approval by the staging signer's person is refused",
  goProof(
    'internal/egret/gate/TestTwoPersonRule',
    'internal/egret/gate/TestStagingSignerMustHaveVerified',
  ),
)

// @obligation AC-33
void test(
  'AC-33: the checks re-run from the built image are recorded and a failed build leaves the running release',
  goProof(
    'internal/egret/gate/TestVerifiedWhenLiveRecorded',
    'internal/egret/gate/TestFailedBuildLeavesTheRunningRelease',
    'internal/egret/TestReleaseImagesReplaceTheImageKey',
  ),
)

// @obligation AC-34
void test(
  'AC-34: the Egret chain contracts and the TypeScript chain kit bundles are checked in Go',
  goProof(
    'internal/contract/TestEveryConformanceFixtureGetsItsExpectedWriterAndReaderResult',
    'internal/contract/TestTheEgretChainContractsAreCheckedInGo',
    'internal/dsse/TestTwoSignerBundleVerifiesBothKeys',
    'internal/dsse/TestBundlesOfTheTypeScriptChainKitVerify',
  ),
)

// @obligation AC-36
void test(
  'AC-36: the connector seams answer the frozen codes, limits and observed-state parts',
  goProof(
    'internal/egret/chain/TestServerCodesEqualTheFrozenList',
    'internal/egret/chain/TestRouteCodesEqualTheSchemas',
    'internal/egret/chain/TestLimiterRefusesABurst',
    'internal/egret/chain/TestLimiterHoldsTwoInFlight',
    'internal/egret/chain/TestLimitAnswersTooManyUploads',
    'internal/egret/chain/TestBodyLimitRefusesOverTheRouteLimit',
    'internal/egret/chain/TestRouteRefusalsAnswerTheirStatusAndSentence',
    'internal/egret/chain/TestKeySetOfSkipsRemovedKeys',
    'internal/egret/TestObservedChainPartsValidateAgainstObservedState110',
    'internal/egret/TestObservedChainPartsOutOfShapeAreRefused',
    'internal/egret/TestReplyCarriesTheReleaseAndApprovalBundles',
    'internal/egret/apply/TestRefusingPolicyCheckStopsBeforeTheGateAndTheExecutor',
    'internal/egret/apply/TestLastingChainRefusalIsCountedOnce',
    'internal/egret/apply/TestPolicyUnknownAppliesOnceThePolicyArrives',
    'internal/egret/apply/TestGateHandsOnTheReplyBundles',
    'internal/egret/observe/TestObserverFillsTheChainPartsFromItsProviders',
  ),
)

// @obligation AC-37
void test(
  'AC-37: the stand-in Egret carries the release and approval bundles in its reply',
  goProof(
    'cmd/standinegret/TestReplyCarriesBundles',
    'cmd/standinegret/TestReplyWithoutBundleFilesCarriesNone',
    'cmd/standinegret/TestStandInRefusesABundleItCannotCarry',
    'cmd/standinegret/TestModeReadsTheBundleFilesAgain',
  ),
)

// @obligation AC-39
void test(
  'AC-39: the real connector wiring takes policies, holds the pipeline to them and makes the release gate for the policy project',
  goProof(
    'cmd/connector/TestWiredChainTakesTheFirstPolicyAndANextOne',
    'cmd/connector/TestWiredChainRefusesAnOutsideSignerBeforeStoring',
    'cmd/connector/TestWiredChainHoldsThePipelineToThePolicy',
    'cmd/connector/TestBreakGlassRunsOnTheServer',
    'cmd/connector/TestWiredGateIsMadeForThePolicyProject',
    'cmd/connector/TestSendThenApply',
    'cmd/standinegret/TestReplyNamesTheHeldReleaseAndImage',
    'cmd/standinegret/TestModeCarriesTheBundles',
  ),
)

// @obligation AC-46
void test(
  'AC-46: a policy PUT checks its digest and a repeat answers as held',
  goProof('internal/egret/policyapi/TestDigestAndRepeat'),
)

// @obligation AC-47
void test(
  'AC-47: the policy route never rolls back or forks the chain',
  goProof('internal/egret/policyapi/TestNoRollbackNoFork'),
)

// @obligation AC-48
void test(
  'AC-48: both upload routes refuse a bad path, an oversized body and a seventh upload in a minute before storing',
  goProof(
    'internal/egret/policyapi/TestRouteRefusesBeforeStoring',
    'internal/egret/policyapi/TestSeventhUploadInAMinuteRefused',
    'internal/egret/policyapi/TestBodyWithNoLengthStopsAtTheLimit',
    'internal/egret/sources/TestUploadLimits',
  ),
)

// @obligation AC-49
void test(
  'AC-49: an interrupted upload leaves nothing behind',
  goProof('internal/egret/sources/TestInterruptedLeavesNothing'),
)

// @obligation AC-50
void test(
  'AC-50: an archive no recent release names is swept after seven days',
  goProof('internal/egret/sources/TestOrphanSweep'),
)

// @obligation AC-51
void test(
  'AC-51: a bundle counts each distinct key once',
  goProof('internal/dsse/TestDistinctKeysOnly'),
)

// @obligation AC-52
void test(
  'AC-52: the policy store refuses an expired policy and a removed key and writes each policy once',
  goProof('internal/egret/policy/TestExpiryAndRemovedKey', 'internal/egret/policy/TestWriteOnce'),
)

// @obligation AC-53
void test(
  'AC-53: an approval statement is bound to this application, environment and policy',
  goProof('internal/egret/gate/TestStatementBinding'),
)

// @obligation AC-54
void test(
  'AC-54: an unmatched commit author blocks production on the server',
  goProof('internal/egret/gate/TestUnmatchedBlocks'),
)

// @obligation AC-55
void test(
  'AC-55: a build past its time limit frees its slot',
  goProof('internal/egret/builder/TestTimeoutFreesSlot'),
)

// @obligation AC-56
void test(
  'AC-56: a build runs under its default quotas',
  goProof('internal/egret/builder/TestDefaultQuotas'),
)

// @obligation AC-57
void test(
  'AC-57: a build needs the free disk floor and stops at its scratch cap',
  goProof('internal/egret/builder/TestDiskFloorAndScratch'),
)

// @obligation AC-58
void test(
  'AC-58: builds queue, a full queue is builder-busy and the same source joins its build',
  goProof('internal/egret/builder/TestQueueAndJoin'),
)

// @obligation AC-61
void test(
  'AC-61: the builder counters are reported as whole numbers',
  goProof('internal/egret/builder/TestBuilderCounts'),
)

// @obligation AC-62
void test(
  'AC-62: the connector built before the chain leaves the new state folders unread',
  goProof('cmd/connector/TestOldConnectorIgnoresStateFolders'),
)

// @obligation AC-63
void test(
  'AC-63: policy acceptance, refusal, break glass, approvals and refused releases each write an audit record',
  goProof(
    'internal/egret/policy/TestAuditRecords',
    'internal/egret/gate/TestApprovalAndRefusalAudit',
    'internal/egret/gate/TestRefusalTriedEverySyncIsAuditedOnce',
  ),
)

// @obligation AC-71
void test(
  'AC-71: a desired state refused with policy-unknown passes once the policy is sent, at the next sync',
  goProof(
    'internal/egret/apply/TestPolicyUnknownAppliesOnceThePolicyArrives',
    'cmd/connector/TestSendThenApply',
  ),
)

// @obligation AC-72
void test(
  'AC-72: every release gate code has a sentence that says the fix',
  goProof(
    'internal/egret/gate/TestEveryCodeHasAFixSentence',
    'internal/egret/apply/TestEachRefusalIsCountedOnce',
    'internal/egret/apply/TestWaitingMemoryIsBounded',
  ),
)

// @obligation AC-73
void test(
  'AC-73: the policy and source stores are content-addressed',
  goProof('cmd/connector/TestContentAddressed'),
)

// @obligation AC-74
void test(
  'AC-74: a state volume that is not writable stops the connector with state-not-writable',
  goProof('cmd/connector/TestStateNotWritable'),
)
