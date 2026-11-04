/**
 * Which tests prove which acceptance criterion of the change that made the guard check what it loads, as
 * package/TestName. These ids are that change's own, kept apart from guard-acceptance-proofs.ts, whose AC-1 and up belong
 * to the Go runtime change. paqad's ac-test-mapping gate reads titles in .test.ts files and never scans _test.go, so
 * guard-load-acceptance.test.ts runs these by name.
 */
const server = 'internal/server/'
const engine = 'internal/engine/'
const plan = 'internal/plan/'

const mistyped = `${server}TestAMistypedAccessIsRefusedAtLoad`
const edited = `${server}TestAPlanEditedToARefusedVersionLosesItsGoodVersionUntilItIsFixed`
const cannotBind = `${engine}TestASkipThatCannotBindFailsTheApprovalAndNothingIsSent`
const heldToTheSkip = `${engine}TestAFallbackOfASkippedApprovalIsHeldToWhatTheSkipRecorded`

export const loadProofs: Record<string, string[]> = {
  'AC-1': [mistyped, 'cmd/guard/TestAGuardStartingOnAMistypedPlanListsTheRefusalAndStartsNoRun'],
  'AC-2': [`${server}TestAMissingRequiredFieldIsRefusedNamingTheParentAndTheField`],
  'AC-3': [`${server}TestAToolFieldOnACodeStepIsRefused`],
  'AC-4': [edited, `${server}TestARunAlreadyStartedFinishesOnThePlanItStartedWith`],
  'AC-5': [`${plan}TestTheSamePlanGetsTheSameSentenceEveryTime`],
  'AC-6': [mistyped],
  'AC-7': [edited],
  'AC-8': [
    `${plan}TestTheEmbeddedSchemaIsAByteCopyOfTheContractsSchema`,
    `${plan}TestACopyOneByteAwayFromTheContractNamesTheCommandThatRefreshesIt`,
  ],
  'AC-9': [
    `${plan}TestEveryCompiledPlanPassesTheCheck`,
    `${server}TestEveryPlanThatMeetsTheLoadCheckPassesItAndTheNamedOnesAreRefused`,
  ],
  'AC-10': [
    `${plan}TestTheEmbeddedSchemaCompiles`,
    `${server}TestEveryPlanThatMeetsTheLoadCheckPassesItAndTheNamedOnesAreRefused`,
  ],
  'AC-14': [`${plan}TestTheSiblingRuleGivesTheSentenceOfEveryRow`],
  'AC-15': [`${plan}TestTheSiblingRuleGivesTheSentenceOfEveryRow`],
  'AC-16': [`${server}TestASiblingReadInAHandWrittenPlanIsRefusedOnReloadWithTheCompilersSentence`],
  'AC-17': [
    mistyped,
    `${engine}TestAnApprovalInAParallelGroupCannotEvaluateBeforeASiblingItReadsHasFinished`,
    `${engine}TestAFalseOnAGroupCannotCountItsApprovalAsSkippedForAWriteOutsideIt`,
    `${engine}TestAnInputChangedBetweenASkipAndTheSendIsRefused`,
    `${engine}TestAStepThatSucceededInAGroupThatLaterFailedKeepsItsKeyOnAResume`,
    `${engine}TestAGatesOutcomeInAnOptionalGroupDoesNotDependOnTiming`,
    `${engine}TestAGateNeverReachedBehindAFailedStepFailsTheRun`,
  ],
  'AC-18': [`${engine}TestAFalseOnAGroupCannotCountItsApprovalAsSkippedForAWriteOutsideIt`],
  'AC-19': [
    `${engine}TestAnApprovalInAGroupWithAConditionBindingAWriteOutsideItIsRefused`,
    heldToTheSkip,
    `${engine}TestAClearFalseStopsAParallelWhoseSiblingGateGaveNoAnswer`,
  ],
  'AC-20': [`${engine}TestAnInputChangedBetweenASkipAndTheSendIsRefused`],
  'AC-21': [`${engine}TestASkipRecordsItsDigestAndTheSameInputIsSentOnce`],
  'AC-22': [cannotBind],
  'AC-23': [cannotBind],
  'AC-24': [cannotBind],
  'AC-25': [`${engine}TestShowFailingOnAFalseConditionFailsTheApprovalAndNothingIsSent`],
  'AC-26': [heldToTheSkip],
  'AC-27': [`${engine}TestEveryRefundRunStaysIdenticalEventForEvent`],
  'AC-29': [`${engine}TestAStepThatSucceededInAGroupThatLaterFailedKeepsItsKeyOnAResume`],
  'AC-30': [
    `${engine}TestARunPausedAfterAParallelGroupResumesWithNothingRunTwice`,
    `${engine}TestChildrenThatHadNotFinishedInAPausedGroupRunOnce`,
  ],
  'AC-31': [`${engine}TestAGatesOutcomeInAnOptionalGroupDoesNotDependOnTiming`],
  'AC-32': [`${engine}TestAGateNeverReachedBehindAFailedStepFailsTheRun`],
  'AC-33': [`${engine}TestAWriteBehindAGateDoesNotStartAfterASiblingFailed`],
  'AC-34': [
    `${engine}TestAWriteInFlightWhenASiblingFailsParksTheRun`,
    `${engine}TestAWriteInFlightBehindAGateCompletesWhenASiblingFails`,
  ],
}

/** The failing-first tests. guard-load-records/red-runs.txt holds a captured FAIL line for each. */
export const failingFirst = [
  'TestAMistypedAccessIsRefusedAtLoad',
  'TestAnApprovalInAParallelGroupCannotEvaluateBeforeASiblingItReadsHasFinished',
  'TestAFalseOnAGroupCannotCountItsApprovalAsSkippedForAWriteOutsideIt',
  'TestAnInputChangedBetweenASkipAndTheSendIsRefused',
  'TestAStepThatSucceededInAGroupThatLaterFailedKeepsItsKeyOnAResume',
  'TestAGatesOutcomeInAnOptionalGroupDoesNotDependOnTiming',
  'TestAGateNeverReachedBehindAFailedStepFailsTheRun',
]
