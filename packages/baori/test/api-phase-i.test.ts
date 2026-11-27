import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import * as api from '../src/api.js'

const commands = [
  'bandCommand',
  'caseAddCommand',
  'caseAddFlagsOf',
  'createCommand',
  'createFlagsOf',
  'createSeams',
  'explainCommand',
  'explainAgentOf',
  'makeConnectorCommand',
  'scaffoldOf',
  'previewCommand',
  'testThroughGuard',
  'loadEnvironments',
  'scanText',
  'estimateTryCost',
  'connectorSkeleton',
] as const

// @obligation AC-91
void test('AC-91 (PI-22): baori/api offers the CLI code paths behind every I10 tool', () => {
  for (const name of commands) assert.equal(typeof api[name], 'function', name)
})

// @obligation AC-91
void test('AC-91 (PI-22): the environments read through baori/api gives one environment when there is no file', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-api-'))
  try {
    const doc = await api.loadEnvironments(root, 'staging')
    assert.deepEqual(Object.keys(doc.environments), ['staging'])
    assert.equal(api.explainAgentOf(['refund']), 'refund')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
