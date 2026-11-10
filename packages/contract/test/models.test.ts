import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkEvent,
  checkModels,
  customEventNames,
  explain,
  modelsFormat,
  schemaIds,
  schemas,
} from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const compiled = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'models', 'models.json'), 'utf8')) as Record<
    string,
    unknown
  >

const entry = (model: string): Record<string, unknown> => ({
  driver: 'anthropic',
  connection: 'anthropic',
  model,
  maxTokens: 1024,
  price: { in: 1, out: 5, currency: 'EUR' },
})

const attempt = (value: Record<string, unknown>): Record<string, unknown> => ({
  type: 'CUSTOM',
  timestamp: 1793714400000,
  runId: 'run_1',
  seq: 4,
  name: 'model.attempt',
  value,
})

const answered = {
  step: { id: 'type', path: 'type', kind: 'ai' },
  model: 'cheap',
  modelId: 'anthropic:claude-haiku-4-5',
  attempt: 1,
  outcome: 'answered',
  cost: { money: { amount: 0.0012, currency: 'EUR' }, tokensIn: 300, tokensOut: 40 },
  estimate: false,
  requestId: 'req_1',
}

void test('FR-2: the example models file passes checkModels at the current format', () => {
  const result = checkModels(compiled())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(compiled().format, modelsFormat)
  assert.equal(schemaIds.models, (schemas.models as { $id: string }).$id)
})

void test('FR-1: a missing price, an empty list or an unknown field is refused', () => {
  assert.ok(checkModels({ ...compiled(), models: { cheap: [entry('claude-haiku-4-5')] } }).ok)
  const unpriced = { ...entry('claude-haiku-4-5'), price: undefined }
  assert.equal(checkModels({ ...compiled(), models: { cheap: [unpriced] } }).ok, false)
  assert.equal(checkModels({ ...compiled(), key: 'x' }).ok, false)
  assert.equal(checkModels({ ...compiled(), models: { cheap: [] } }).ok, false)
})

void test('FR-5: model.attempt is a custom event with a closed value', () => {
  assert.ok(customEventNames.includes('model.attempt'))
  const ok = checkEvent(attempt(answered))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  const timedOut = {
    ...answered,
    outcome: 'timeout',
    estimate: true,
    reason: 'the call ran out of time',
  }
  assert.ok(checkEvent(attempt(timedOut)).ok)
  assert.equal(checkEvent(attempt({ ...answered, key: 'sk-ant' })).ok, false)
  assert.equal(checkEvent(attempt({ ...answered, body: '{}' })).ok, false)
  assert.equal(checkEvent(attempt({ ...answered, outcome: 'maybe' })).ok, false)
})

void test('AC-26: a price may pin cache rates and an attempt cost carries its cache token counts', () => {
  const cachedPrice = { in: 1, out: 5, cacheWrite: 1.25, cacheRead: 0.1, currency: 'EUR' }
  const cached = { ...entry('claude-haiku-4-5'), price: cachedPrice }
  assert.ok(checkModels({ ...compiled(), models: { cheap: [cached] } }).ok)
  const cost = { ...answered.cost, cached: true, cacheWriteTokens: 300, cacheReadTokens: 1200 }
  const ok = checkEvent(attempt({ ...answered, cost }))
  assert.ok(ok.ok, ok.ok ? '' : explain(ok.problems))
  assert.equal(
    checkEvent(attempt({ ...answered, cost: { ...cost, cacheReadTokens: -1 } })).ok,
    false,
  )
})
