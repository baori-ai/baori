import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkModels, explain } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { drivers, registerDrivers } from '../src/connections/drivers.js'
import { connectionHealth } from '../src/connections/health.js'
import { asDriver, modelDrivers } from '../src/models/registry.js'
import { within } from './config-support.js'
import { compileWith, modelConnections, shopRoot } from './model-support.js'

void test('FR-2: config/models.ts compiles to a valid models file with each step prompt', () => {
  const models = compileWith({})
  const checked = checkModels(models)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(Object.keys(models.prompts), ['classify-ticket', 'draft-refund-reply'])
  assert.equal(models.models.cheap?.[0]?.connection, 'anthropic')
  assert.doesNotMatch(JSON.stringify(models), /ANTHROPIC_API_KEY|sk-ant/u)
})

void test('FR-1: the project reads the anthropic driver from its package metadata only', () => {
  const [anthropic, ...others] = modelDrivers(shopRoot)
  assert.equal(others.length, 0)
  assert.ok(anthropic)
  assert.equal(anthropic.driver, 'anthropic')
  assert.equal(anthropic.version, '2023-06-01')
  for (const id of Object.keys(anthropic.models)) assert.doesNotMatch(id, /-latest$/u)
  const driver = asDriver(anthropic)
  assert.deepEqual(
    [driver.secret('key'), driver.secret('model'), driver.hosts],
    [true, false, false],
  )
})

void test('a project with no model driver package, or an unreadable one, has none', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-models-'))
  try {
    assert.deepEqual(modelDrivers(root), [])
    writeFileSync(
      join(root, 'package.json'),
      '{"dependencies":{"@baori/model-ghost":"*","@baori/model-anthropic":"*"}}',
    )
    assert.deepEqual(modelDrivers(root), [])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('FR-10, AC-16: doctor shows a model connection grey without its key and green with it', () => {
  registerDrivers(modelDrivers(shopRoot).map(asDriver))
  assert.ok(drivers.has('anthropic'))
  const granted = new Set(['anthropic'])
  const [grey] = connectionHealth(modelConnections, { granted, present: new Set() })
  assert.ok(grey)
  assert.equal(grey.state, 'grey')
  assert.deepEqual(grey.missing, ['ANTHROPIC_API_KEY not set'])
  const [green] = connectionHealth(modelConnections, {
    granted,
    present: new Set(['ANTHROPIC_API_KEY']),
  })
  assert.ok(green)
  assert.equal(green.state, 'green')
})

void test('FR-2: the sealed config child gives config/models.ts as written', async () => {
  const source =
    "import { defineModels } from 'BAORI'\n\nexport const m = defineModels({ cheap: ['anthropic:x'] })\n"
  const compiled = await within({ 'config/models.ts': source }, (root) => runConfig(root))
  assert.deepEqual(compiled.models, { cheap: ['anthropic:x'] })
})
