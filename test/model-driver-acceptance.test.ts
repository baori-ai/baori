import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

/** Each automated criterion of the Anthropic model driver, with the file and test name that proves it. */
const proofs: Record<string, [string, string][]> = {
  'AC-1': [
    ['test/model-driver-acceptance.test.ts', 'every criterion of the Anthropic model driver'],
  ],
  'AC-2': [
    [
      'runtime/internal/engine/model_leak_test.go',
      'TestAC2TheKeyIsInNoEventLogOrErrorSentenceOfALiveRun',
    ],
    ['runtime/internal/models/anthropic/client_test.go', 'NeverCarriesTheBody'],
    ['packages/baori/test/models-compile.test.ts', 'compiles to a valid models file'],
  ],
  'AC-3': [['packages/baori/test/cli-dev-live.test.ts', 'AC-3: dev --live hands the key']],
  'AC-4': [
    ['runtime/internal/engine/budget_test.go', 'TestAC4SpendEqualToTheBudget'],
    ['runtime/internal/engine/modelcall/budget_test.go', 'TestAC4ATokenBudgetIsReached'],
  ],
  'AC-5': [['runtime/internal/engine/budget_test.go', 'TestAC5RunSpendIsTheSum']],
  'AC-6': [
    ['runtime/internal/engine/budget_test.go', 'TestAC4ACallWhoseWorstCaseDoesNotFitIsRefused'],
  ],
  'AC-7': [['runtime/internal/engine/modelcall/modelcall_test.go', 'TestAC7ACallPastItsLimit']],
  'AC-8': [['runtime/internal/engine/budget_test.go', 'TestAC8AFallbackThatSpendsNoTokens']],
  'AC-9': [
    [
      'runtime/internal/engine/modelcall/modelcall_test.go',
      'TestAC9WhenTheFirstModelStaysTransient',
    ],
  ],
  'AC-10': [
    ['runtime/internal/engine/modelcall/modelcall_test.go', 'TestAC10ASchemaInvalidAnswer'],
  ],
  'AC-11': [
    ['runtime/internal/engine/modelcall/modelcall_test.go', 'TestAC11ARefusalIsNeverRetried'],
  ],
  'AC-12': [
    ['runtime/internal/engine/modelcall/modelcall_test.go', 'TestAC12A429WaitsItsCappedRetryAfter'],
  ],
  'AC-13': [['packages/baori/test/model-error-cases.ts', 'AC-13: a manifest model name']],
  'AC-14': [
    ['runtime/internal/engine/modelcall/modelcall_test.go', 'TestAC14AnUngrantedModelConnection'],
  ],
  'AC-15': [
    ['runtime/internal/models/anthropic/client_test.go', 'TestAC15AnAnsweredCall'],
    ['runtime/internal/models/models_test.go', 'AC-15 host'],
    ['runtime/cmd/guard/models_test.go', 'TestAC15TheGuardsTransportReadsNoProxy'],
  ],
  'AC-16': [
    ['packages/baori/test/cli-dev-live.test.ts', 'AC-16: a grey model connection'],
    ['packages/baori/test/models-compile.test.ts', 'FR-10, AC-16'],
  ],
  'AC-17': [
    ['packages/baori/test/cli-dev-live.test.ts', 'AC-17: a green start'],
    ['packages/view/test/reduce-view.test.ts', 'AC-17: with live models'],
    ['runtime/internal/server/server_test.go', 'TestAC17TheListingSaysModelsAreLive'],
  ],
  'AC-18': [
    ['packages/baori/test/cli-dev-live.test.ts', 'AC-18: without --live'],
    ['runtime/cmd/guard/models_test.go', 'TestAC18WithoutModelsLiveTheGuardCallsNoModel'],
  ],
  'AC-19': [['examples/acme-shop/agents/tests/support/models.test.ts', 'AC-19']],
  'AC-20': [['test/live-smoke.test.ts', 'AC-20: the live smoke is off by default']],
}

void test('every criterion of the Anthropic model driver names a test that exists', () => {
  for (const [criterion, list] of Object.entries(proofs)) {
    for (const [file, name] of list) {
      assert.ok(readFileSync(file, 'utf8').includes(name), `${criterion}: ${file} has no ${name}`)
    }
  }
})
