import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { checkModels, explain, type Connections } from '@baori/contract'

import type { ModelDriver } from '../src/models/registry.js'
import { asDriver } from '../src/models/registry.js'
import { compileWith } from './model-support.js'

const driverAt = (name: string): ModelDriver =>
  (
    JSON.parse(
      readFileSync(new URL(`../../model-${name}/package.json`, import.meta.url), 'utf8'),
    ) as { baori: ModelDriver }
  ).baori

const both: Connections = {
  format: 1,
  connections: {
    openai: {
      driver: 'openai',
      settings: {},
      env: [{ setting: 'key', key: 'OPENAI_API_KEY', fallback: false }],
    },
    local: {
      driver: 'local',
      settings: {},
      env: [{ setting: 'url', key: 'LOCAL_MODEL_URL', fallback: false }],
    },
  },
}

const eur = { in: 1, out: 4, currency: 'EUR' }

void test('AC-28: the OpenAI and local metadata compile through the same models file', () => {
  const models = compileWith({
    drivers: [driverAt('openai'), driverAt('local')],
    connections: both,
    specs: {
      cheap: [{ model: 'openai:gpt-5-mini-2025-08-07', price: eur }, 'local:llama3.1-8b'],
      strong: [{ model: 'openai:gpt-5-2025-08-07', price: eur }],
    },
  })
  const checked = checkModels(models)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(models.models.cheap?.[1], {
    driver: 'local',
    connection: 'local',
    model: 'llama3.1-8b',
    maxTokens: 1024,
    price: { in: 0, out: 0, currency: 'USD' },
  })
  assert.doesNotMatch(JSON.stringify(models), /OPENAI_API_KEY|LOCAL_MODEL_URL|api\.openai\.com/u)
})

void test('AC-29: the local driver needs its url, takes an optional key and keeps only the key secret', () => {
  const local = asDriver(driverAt('local'))
  assert.deepEqual([local.accepts, local.needs], [['url', 'key'], ['url']])
  assert.deepEqual([local.secret('key'), local.secret('url')], [true, false])
  const openai = asDriver(driverAt('openai'))
  assert.deepEqual([openai.accepts, openai.needs, openai.secret('key')], [['key'], ['key'], true])
})

void test('the OpenAI metadata pins dated ids with a dated price source, and never an alias', () => {
  const openai = driverAt('openai') as ModelDriver & {
    prices: { source: string; checked: string; embeddingsSource: string; embeddingsChecked: string }
  }
  for (const id of Object.keys(openai.models)) assert.match(id, /-\d{4}-\d{2}-\d{2}$/u)
  assert.match(openai.prices.checked, /^\d{4}-\d{2}-\d{2}$/u)
  assert.match(openai.prices.embeddingsChecked, /^\d{4}-\d{2}-\d{2}$/u)
  assert.match(openai.prices.embeddingsSource, /^https:\/\/developers\.openai\.com\//u)
})
