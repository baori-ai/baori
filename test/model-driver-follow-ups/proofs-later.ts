const engine = 'runtime/internal/engine'
const models = 'runtime/internal/models'

/** The parking, caching, driver and streaming criteria of the model driver follow-ups (AC-20 to AC-36). */
export const laterFollowUpProofs: Record<string, [string, string][]> = {
  'AC-20': [[`${engine}/park_test.go`, 'TestAC20AStopEndsTheParkedRunStoppedNamingWhoActed']],
  'AC-21': [
    [`${engine}/park_test.go`, 'TestAC21AParkedRunNobodyAnswersStopsOnItsOwnAfterTheWait'],
    [`${engine}/park_test.go`, 'TestAC21AParkedRunEmitsRunParkedWithTheBudgetTheSpendAndTheLimit'],
  ],
  'AC-22': [
    [`${engine}/park_test.go`, 'TestAC22TheFirstRaiseLandsAndASecondIsToldTheRunMovedOn'],
    [
      'runtime/internal/server/settle_test.go',
      'TestAC22ABudgetAnswerNeedsRaiseOrStopAndARunNotParkedAtItsBudgetIsToldItMovedOn',
    ],
  ],
  'AC-23': [
    [
      `${engine}/park_test.go`,
      'TestAC23ARaiseNotAboveTheSpendOrAboveTheMostIsRefusedAndAnAcceptedOneIsRecorded',
    ],
    ['packages/contract/test/budget.test.ts', 'AC-23: budget.raised names who raised'],
  ],
  'AC-24': [
    ['packages/view/test/budget-card.test.ts', 'AC-24: an empty, non-number or not-higher limit'],
    ['packages/view/test/budget-card.test.ts', 'AC-24: both actions are buttons in the tab order'],
  ],
  'AC-25': [
    ['packages/view/test/budget-card.test.ts', 'AC-25: the card names the budget reached'],
    ['packages/view/test/budget-card.test.ts', 'AC-25: a refusal such as a run that moved on'],
  ],
  'AC-26': [
    [`${models}/models_test.go`, 'TestAC26CacheWritesAndReadsArePricedAtTheirOwnRates'],
    [`${models}/models_test.go`, 'TestAC26AnAnswerWithNoCacheCountsPricesPlainInputOnly'],
    [`${models}/anthropic/client_test.go`, 'TestAC26CacheWriteAndReadTokensAreReadFromTheUsage'],
    ['packages/contract/test/models.test.ts', 'AC-26: a price may pin cache rates'],
  ],
  'AC-27': [
    [
      `${models}/anthropic/client_test.go`,
      'TestAC27TheSystemPromptAndTheToolDefinitionCarryCacheControlAndNothingElseDoes',
    ],
  ],
  'AC-28': [
    [
      `${engine}/stream_test.go`,
      'TestAC31AC28EachDriverStreamsTheAnswerLiveAndNoEventCarriesTheKey',
    ],
    [
      `${models}/openai/client_test.go`,
      'TestAC28EveryEndingIsClassifiedWithNoBodyAndNoKeyInItsReason',
    ],
    [`${models}/local/client_test.go`, 'TestAC28AnErrorFromTheLocalServerCarriesNoBodyAndNoKey'],
    [
      'runtime/cmd/guard/models_test.go',
      'TestAC28TheGuardCallsTheOpenAIAndTheLocalDriverThroughOneTable',
    ],
  ],
  'AC-29': [
    [
      `${models}/local/client_test.go`,
      'TestAC29ANonLoopbackHostOrAnotherSchemeIsRefusedBeforeAnyRequest',
    ],
    [
      `${models}/local/client_test.go`,
      'TestAC29NoAuthorizationHeaderIsSentUnlessTheConnectionNamesAKey',
    ],
    [
      'runtime/cmd/guard/models_test.go',
      'TestAC29ALocalConnectionOffThisMachineOrWithNoURLStopsTheGuard',
    ],
  ],
  'AC-30': [
    [
      `${models}/local/client_test.go`,
      'TestAC30AServerWithNoUsageCountsTheMostInputPlusMaxOutputAsAnEstimate',
    ],
    [`${models}/models_test.go`, 'TestAC30AFreeModelCostsTokensAndNoMoney'],
  ],
  'AC-31': [
    [
      `${engine}/stream_test.go`,
      'TestAC31AC28EachDriverStreamsTheAnswerLiveAndNoEventCarriesTheKey',
    ],
    [
      `${engine}/modelcall/stream_test.go`,
      'TestAC31StreamedTextMergesAboutEvery100msAndJoinsToTheAnswer',
    ],
    [
      `${models}/anthropic/stream_test.go`,
      'TestAC31AnAnthropicStreamHandsOnTheAnswerTextInOrderAndNothingElse',
    ],
    [`${models}/openai/stream_test.go`, 'TestAC31AnOpenAIStreamHandsOnTheArgumentsInOrderAndNoKey'],
    [`${models}/local/stream_test.go`, 'TestAC31ALocalStreamFromItsHttptestServerJoinsToTheAnswer'],
  ],
  'AC-32': [
    [
      `${engine}/modelcall/stream_test.go`,
      'TestAC32ABrokenStreamIsTriedOnceMoreWithAFreshReservationThenFails',
    ],
    ['packages/view/test/stream-text.test.ts', 'AC-32: a broken stream leaves its partial text'],
  ],
  'AC-33': [
    [`${engine}/modelcall/public_test.go`, 'TestAC33OnlyASchemaWithNoFieldBeyondPublicMayStream'],
    ['packages/view/test/stream-text.test.ts', 'AC-33: a step whose data is not public'],
  ],
  'AC-34': [
    ['packages/view/test/stream-text.test.ts', 'AC-34: streamed markup shows as plain text'],
  ],
  'AC-35': [
    ['packages/view/test/stream-text.test.ts', 'AC-35: a replay plays from recorded events only'],
  ],
  'AC-36': [
    [
      'packages/view/test/stream-text.test.ts',
      'AC-36: only a change of state is announced politely',
    ],
  ],
}
