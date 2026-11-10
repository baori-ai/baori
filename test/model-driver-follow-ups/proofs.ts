const engine = 'runtime/internal/engine'

/**
 * Each automated criterion of the model driver follow-ups (issues 21 to 27), with the file and
 * test name that proves it: AC-1 to AC-19 here, the rest in proofs-later.ts.
 * Their ids overlap those of the first Anthropic driver (test/model-driver-acceptance.test.ts), so
 * every test that reads this table says "follow-ups" and the two never mix.
 */
export const followUpProofs: Record<string, [string, string][]> = {
  'AC-1': [
    ['test/no-real-provider.test.ts', 'AC-1: no Go test sends to a provider'],
    ['test/no-real-provider.test.ts', 'AC-1: each driver test reaches its model through a stub'],
  ],
  'AC-2': [
    [`${engine}/budget_test.go`, 'TestAC2TwoParallelAIStepsCannotBothPassOnTheSameRemainingBudget'],
    [`${engine}/ledger/ledger_test.go`, 'TestAC2ManyCallsAtOnceNeverHoldMoreThanTheEnvelope'],
  ],
  'AC-3': [
    [
      `${engine}/ledger/ledger_test.go`,
      'TestAC3AReservationExactlyEqualToTheRemainderPassesAndOneCentMoreIsRefused',
    ],
    [`${engine}/modelcall/budget_test.go`, 'TestAC3ARemainderExactlyEqualToTheReservationPasses'],
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC3ARemainderOneCentShortOfTheReservationIsRefused',
    ],
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC3ATokenRemainderOneTokenShortOfTheReservationIsRefused',
    ],
  ],
  'AC-4': [
    [`${engine}/budget_test.go`, 'TestAC4ACallWhoseWorstCaseDoesNotFitIsRefusedAndNothingIsSpent'],
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC4ACallWhoseWorstCaseDoesNotFitIsRefusedEvenIfItsAnswerWouldHave',
    ],
  ],
  'AC-5': [
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC5ASucceededCallSettlesAtItsReportedCostWithNothingLeftOpen',
    ],
    [`${engine}/ledger/ledger_test.go`, 'TestAC5ASettledCallStaysHeldUntilItsStepLands'],
  ],
  'AC-6': [
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC6AProviderErrorWithNoBilledUsageReleasesItsReservation',
    ],
    [`${engine}/ledger/ledger_test.go`, 'TestAC6AReleasedReservationLeavesTheBudgetAsBefore'],
  ],
  'AC-7': [
    [`${engine}/modelcall/budget_test.go`, 'TestAC7ATimedOutCallSettlesAtItsMaxCostAsAnEstimate'],
  ],
  'AC-8': [
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC8ARetryReservesAgainUnderAFreshAttemptIDAndCountsEachAttemptOnce',
    ],
  ],
  'AC-9': [
    [
      'runtime/internal/store/spend/spend_test.go',
      'TestAC9AReservationLeftOpenByACrashedGuardSettlesAtItsWorstCaseOnStart',
    ],
  ],
  'AC-10': [
    [
      'runtime/internal/store/spend/spend_test.go',
      'TestAC10MonthSpendSurvivesARestartAndANewMonthStartsFromZero',
    ],
    [`${engine}/envelopes_test.go`, 'TestAC10MonthSpendCarriesIntoTheNextRunAndRefusesItOnceSpent'],
    [
      'runtime/cmd/guard/models_test.go',
      'TestAC10AGuardWithLiveModelsKeepsItsMonthSpendInTheSpendRecord',
    ],
  ],
  'AC-11': [
    ['runtime/internal/store/spend/spend_test.go', 'TestAC11ManyWritersAtOnceLoseAndDoubleNothing'],
  ],
  'AC-12': [
    [
      'runtime/internal/store/spend/spend_test.go',
      'TestAC12ATornLastLineIsSkippedCutAndWarnedAbout',
    ],
  ],
  'AC-13': [
    [
      'runtime/internal/store/spend/spend_test.go',
      'TestAC13AnUnknownFormatVersionLeavesTheRecordUnreadable',
    ],
    [`${engine}/envelopes_test.go`, 'TestAC13AnUnreadableSpendRecordRefusesTheRunAsBudgetReached'],
  ],
  'AC-14': [
    [`${engine}/envelopes_test.go`, 'TestAC14AnAgentWhoseMonthIsSpentIsRefusedBeforeAnyStep'],
  ],
  'AC-15': [
    ['runtime/internal/store/spend/spend_test.go', 'TestAC15OnlyThisAgentsCurrentMonthCounts'],
  ],
  'AC-16': [
    [`${engine}/envelopes_test.go`, 'TestAC16ARetryIsNotAnotherStepAndStepThreeOfTwoEndsTheRun'],
    [`${engine}/envelopes_test.go`, 'TestAC16AtTheStepsLimitTheStepsFallbackTakesOver'],
  ],
  'AC-17': [
    [
      `${engine}/envelopes_test.go`,
      'TestAC17TheTimeBudgetCutsACallOffAndDoesNotCountAnApprovalWait',
    ],
  ],
  'AC-18': [
    [`${engine}/park_test.go`, 'TestAC18AnAgentWithNoParkSettingFailsAtItsBudget'],
    ['packages/contract/test/budget.test.ts', 'AC-18: a plan budget may opt in to parking'],
  ],
  'AC-19': [
    [`${engine}/park_test.go`, 'TestAC19ARaiseResumesTheParkedStepAndRepeatsNoFinishedCall'],
    [
      `${engine}/modelcall/budget_test.go`,
      'TestAC19AnAgentThatParksWaitsAtItsBudgetWithNoFallback',
    ],
  ],
}
