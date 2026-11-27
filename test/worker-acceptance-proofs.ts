/**
 * Which Go tests prove which acceptance criterion of the worker change, as package/TestName. These ids are that change's
 * own. paqad's ac-test-mapping gate reads the titles in worker-acceptance.test.ts, which runs these by name.
 */
const engine = 'internal/engine/'
const approval = 'internal/store/approval/'
const server = 'internal/server/'
const plan = 'internal/plan/'

export const workerProofs: Readonly<Record<string, readonly string[]>> = {
  'AC-27': [
    `${approval}TestAnAnswerOnlyCountsBeforeTheDeadline`,
    `${engine}TestAnAnswerBeforeTheDeadlineCounts`,
    `${engine}TestAnAnswerAtOrAfterTheDeadlineIsRefusedAndStopsTheRun`,
  ],
  'AC-28': [
    `${engine}TestEveryLateAnswerGetsTheOneSentence`,
    `${server}TestEveryLateAnswerAnswersConflictWithTheSentence`,
  ],
  'AC-29': [
    `${engine}TestAnUnansweredApprovalStopsWithItsReasonAndSendsNothing`,
    `${engine}TestTheOnFailedChannelHearsOnceAndTheOtherwiseAlertBehavesAsADecline`,
    `${engine}TestTheReopenLeavesTheDeadlineAlone`,
    `${engine}TestTheFakesModeShorteningNeverTouchesWithin`,
  ],
  'AC-30': [`${engine}TestAFourEyesApprovalWithOneAnswerSaysWhoAnsweredAndWhoDidNot`],
  'AC-31': [`${engine}TestTheSweepAndALateAnswerRacingWriteOneExpiryBeforeTheFinish`],
  'AC-32': [`${engine}TestARunStartedAfterAnExpiryReachesTheApprovalAgainAndCanSend`],
  'AC-33': [
    `${engine}TestTheWatchStopsOnCancelAndWaitNeverWaitsOnADeadline`,
    `${engine}TestTheWatchStopsOnCancelWhileARunsDriveIsBusy`,
  ],
  'AC-34': [`${engine}TestEveryRefundRunStaysIdenticalEventForEvent`],
  'AC-35': [`${plan}TestTheSchemaTakesTheSixOpsOfACheckAndRefusesTheRest`],
  'AC-37': [
    `${engine}TestTheGuardsOwnCheckDecidesWhetherAFalseSkips`,
    `${engine}TestNumbersCompareByValueWhateverGoTypeHoldsThem`,
  ],
  'AC-38': [
    `${engine}TestEveryKindOfDistrustHasItsOwnSentence`,
    `${engine}TestOutsideContentBehindAnAgreeingFalseAsks`,
  ],
  'AC-39': [`${engine}TestTheLineHoldsEveryNumberInTheBoundWrite`],
  'AC-40': [`${engine}TestAnApprovalRaisedByADisagreementHasTheOrdinaryExits`],
}

/** AC-36 is the compiler's: these TypeScript test files prove its table and the bytes of the refund plan. */
export const conditionCheckTable = 'packages/baori/test/condition-check.test.ts'
export const refundPlanBytes = 'examples/acme-shop/agents/tests/support/refund-plan.test.ts'
