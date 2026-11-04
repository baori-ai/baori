/**
 * Which Go tests prove which acceptance criterion of the Go runtime change, as package/TestName.
 *
 * The table exists because paqad's ac-test-mapping gate reads titles in .test.ts files and never
 * scans _test.go, so the Go tests' @obligation tags do not count (decision
 * D-01M6JKVDQH2F6EH6KVRHC3VCWN). It can go once paqad reads _test.go. The table is written out by
 * hand and guard-acceptance.test.ts holds it equal to the tags. AC-20 has no Go test: it runs the gates.
 * AC-23's Go test cannot fail until the guard reads a secret; that weakness is recorded as debt.
 */
export const provenBy: Record<string, string[]> = {
  'AC-1': [
    'internal/plan/TestDecodeRefusesWhatTheContractDoesNotAllow',
    'internal/plan/TestDecodingAndEncodingTheExampleGivesTheSameJSON',
    'internal/plan/TestExamplePlanDecodesWithTheFieldsTheGuardUses',
  ],
  'AC-2': [
    'internal/engine/TestStepsRunInPlanOrder',
    'internal/engine/TestTheRefundPlanRunsInTheOrderOfTheExampleStream',
  ],
  'AC-3': [
    'internal/engine/TestARequiredChildsFailureCancelsItsSiblingAndFailsTheGroup',
    'internal/engine/TestAnOptionalChildsFailureLeavesItsKeyNullAndTheRunContinues',
  ],
  'AC-4': ['internal/engine/TestAGateThatFailsStopsTheRun'],
  'AC-5': [
    'internal/engine/TestTheRefundIsApprovedWithAChangeAndFinishesWithIt',
    'internal/engine/TestTheRunWaitsAtAnApprovalAndAnAnswerWithAChangeFinishesIt',
  ],
  'AC-6': ['internal/engine/TestTheExecuteTimeCheckRefusesAWriteThatChanged'],
  'AC-7': [
    'internal/engine/TestASecondAnswerIsRefusedAndDoesNotResumeTheRunAgain',
    'internal/engine/TestTwoAnswersAtOnceResumeTheRunOnce',
  ],
  'AC-8': [
    'internal/engine/TestAWriteWithNoAnswerIsUnknownAndASameIdRetryResolvesIt',
    'internal/engine/TestTheFallbackRunsAfterAFailedOutcome',
  ],
  'AC-9': [
    'internal/engine/TestAChangedInputUnderTheSameOperationIsRefused',
    'internal/engine/TestAWriteGoesFromPendingThroughSentToDone',
    'internal/engine/TestAWriteIsOnRecordBeforeItLeaves',
    'internal/engine/TestEveryTryOfAWriteReusesItsOperationIdAndAnotherRunGetsANewOne',
  ],
  'AC-10': [
    'internal/engine/TestASecondClaimOfTheSameKeyIsRefusedEveryTime',
    'internal/store/memory/TestAKeyIsClaimedByOneOperationEver',
  ],
  'AC-11': ['internal/engine/TestATenMinuteWaitInFakesModeIsShortened'],
  'AC-12': [
    'internal/engine/TestADeliveredEventResumesTheRunOnceWithItsPayload',
    'internal/engine/TestAnEventThatDoesNotMatchLeavesTheRunWaiting',
  ],
  'AC-13': ['internal/engine/TestCostsAddUpExactly'],
  'AC-14': [
    'internal/engine/TestTheRefundIsApprovedWithAChangeAndFinishesWithIt',
    'internal/schema/TestCompileRefusesWhatItCannotCheck',
    'internal/schema/TestEveryLineOfTheExampleStreamIsValid',
  ],
  'AC-15': [
    'internal/server/TestABadFromIsRefused',
    'internal/server/TestASubscriberAttachedMidRunGetsEveryLaterEventExactlyOnce',
    'internal/server/TestReplayStartsAtTheAskedSeqAndRunsToTheEnd',
    'internal/server/TestTheEventsOfAnUnknownRunAreNotFound',
  ],
  'AC-16': ['internal/engine/TestAResumedRunMakesNoSecondCallForFinishedSteps'],
  'AC-17': [
    'internal/engine/TestAPersonSayingItDidNotHappenFailsTheStepWithoutItsFallback',
    'internal/engine/TestAPersonSayingTheWriteHappenedCarriesTheRunOn',
    'internal/engine/TestASecondSettlementIsRefused',
    'internal/server/TestAParkedRunIsListedAndSettledOnceOverTheAPI',
  ],
  'AC-18': ['internal/engine/TestAPlanTheGuardCannotRunIsRefusedBeforeAnyStep'],
  'AC-19': [
    'cmd/guard/TestOutsideEventsFromAnotherMachineAreRefused',
    'cmd/guard/TestServeAnswersTheAPIAndStopsWhenCancelled',
  ],
  'AC-21': [
    'internal/server/TestAClientFollowsARunLiveThroughTheApprovalToTheEnd',
    'internal/server/TestAClientSeesADeclineStopTheRun',
    'internal/server/TestARunStartsAtOnceAndAnAnswerOverTheAPIFinishesIt',
  ],
  'AC-22': [
    'internal/engine/TestAReadRetriesAnyBadAnswerFromTheWorker',
    'internal/engine/TestAReadThatKeepsFailingUsesItsFallbackOrFails',
    'internal/engine/TestAWorkerUnreachableForTheWholeRunEndsItWithARunError',
  ],
  'AC-23': ['internal/engine/TestTheWorkerAndTheEventsNeverSeeASecretValue'],
  'AC-24': [
    'cmd/guard/TestBadCommandsAndFlagsAnswerASentence',
    'internal/server/TestOversizedUnknownAndMalformedBodiesAreRefusedEverywhere',
  ],
  'AC-25': [
    'internal/engine/TestAnAnswerRaisingTheAmountIsRefusedAndLeavesTheSlotOpen',
    'internal/server/TestARaiseOverTheAPIIsRefusedWithASentence',
    'internal/store/memory/TestARefusedRaiseRecordsNothingAndLeavesTheSlotOpen',
  ],
  'AC-26': ['internal/engine/TestAFailedApprovalRefusesItsWriteEvenWhenThePlanCarriesOn'],
  'AC-27': ['internal/server/TestAPostThatLooksWrongIsRefusedEverywhereAndChangesNothing'],
  'AC-28': [
    'internal/engine/TestALaterChangeNeedsTheEarlierApproverAgainBeforeTheWriteRuns',
    'internal/store/memory/TestAChangeInvalidatesEarlierApprovalsOnlyWhenItChangesSomething',
  ],
  'AC-29': [
    'internal/engine/TestTheSameSettlementTwiceNeverLandsOnTheOtherWrite',
    'internal/server/TestTheSameSettlementPostedTwiceGetsAConflictAndTheOtherWriteStaysUnknown',
  ],
  'AC-30': ['internal/engine/TestLoweringTheAmountDoesNotDropTheSecondApprovalOfALargeOrder'],
  'AC-31': [
    'internal/engine/TestABindingNeverCrossesASubAgentInEitherDirection',
    'internal/engine/TestANestedStepWithTheSameIdNeverTakesTheBindingFromTheRealWrite',
  ],
  'AC-32': ['internal/engine/TestAnEarlierChangeSurvivesALaterChangeToAnotherField'],
  'AC-33': ['internal/server/TestAnAnswerFromBeforeAChangeGetsAConflictAndRecordsNothing'],
  'AC-34': [
    'internal/engine/TestANumberHeldAsTextCannotBeRaisedAndTheWriteIsNotSent',
    'internal/engine/TestAnAmountBelowZeroIsRefusedAndTheWriteIsNotSent',
  ],
  'AC-35': ['internal/engine/TestAFailedAmbiguousApprovalRefusesEveryCandidateWrite'],
  'AC-36': ['internal/engine/TestAnApprovalBindsTheWriteAndNotAStepOfThatNameThatIsNoWrite'],
  'AC-37': [
    'internal/engine/TestDigitsOverAnObjectBaselineAreRefusedAndTheWriteIsNotSent',
    'internal/store/memory/TestDigitsOverAnObjectOrAListBaselineAreRefused',
  ],
  'AC-38': [
    'internal/bind/TestCheckCarriedHoldsOnlyTheApprovedFields',
    'internal/engine/TestAFallbackCarryingTheApprovedValuesRuns',
    'internal/engine/TestAFallbackThatLeavesTheApprovedValuesIsRefused',
    'internal/engine/TestTheRefundPlansFallbackIsRefusedWithAnotherAmount',
    'internal/engine/TestTheRefundPlansFallbackRunsAfterAFailedWriteWithTheApprovedValues',
  ],
  'AC-39': [
    'internal/engine/TestAGateTheWorkerCouldNotEvaluateFailsTheRunAndDoesNotStopIt',
    'internal/engine/TestAMalformedConditionAnswerAfterAChangeRefusesTheWrite',
    'internal/engine/TestAMalformedConditionAnswerFailsAGateAndReadsNeitherFalseNorTrue',
    'internal/engine/TestAMalformedConditionAnswerFailsTheApprovalAndSendsNothing',
    'internal/engine/TestAMalformedConditionAnswerOnAWriteDoesNotSendIt',
    'internal/engine/TestAMalformedConditionAnswerRefusesTheWriteWhenThePlanCarriesOn',
    'internal/engine/TestAMalformedMapAnswerFailsAnApprovalThatShowsValues',
    'internal/engine/TestANullAnswerToAWriteIsNoAnswerAndParksTheRun',
    'internal/engine/TestAWellFormedFalseStillSkipsTheApproval',
    'internal/worker/TestANullBodyIsNoAnswerOnEveryEndpoint',
    'internal/worker/TestConditionWithoutABooleanResultIsAnError',
  ],
  'AC-40': [
    'internal/engine/TestAFallbackNamingTheApprovalOfItsOriginRuns',
    'internal/engine/TestAWriteBoundByAnotherApprovalThanTheOneItNamesIsRefused',
    'internal/engine/TestAWriteNamingAnApprovalAsTheFallbackOfAnUnboundStepIsRefused',
    'internal/engine/TestAWriteNamingAnApprovalThatAnEarlierWriteTookIsRefused',
    'internal/engine/TestAWriteNamingAnApprovalThatBindsItRuns',
    'internal/engine/TestAWriteNamingAnApprovalThatWasSkippedRuns',
  ],
  'AC-41': [
    'internal/engine/TestACaseVariantConditionKeyFailsTheApprovalAndSendsNothing',
    'internal/engine/TestATrueBesideACaseVariantFalseAsksThePeople',
    'internal/worker/TestConditionReadsTheExactKeyWhateverIsBesideIt',
    'internal/worker/TestConditionTakesNoResultFromACaseVariantKey',
    'internal/worker/TestTheLastOfASameKeyDuplicateDecidesEvenWhenItIsNoBoolean',
  ],
}
