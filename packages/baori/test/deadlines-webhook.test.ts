import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { compile } from './__fixtures__/compile.js'

const repo = join(import.meta.dirname, '../../..')
const decisions = readFileSync(join(repo, 'docs/decisions-during-build.md'), 'utf8').split('\n')

const changed = { deadlines: { modelBatch: '2d', webhook: '1w' } }

// @obligation AC-29
// @obligation SD-09
void test('AC-29: deadlines.webhook and deadlines.modelBatch are checked config, never compiled into the plan (decisions:1904-1910)', async () => {
  const recorded = decisions.slice(1903, 1910).join('\n')
  assert.match(recorded, /Deadlines on every parked step/u)
  assert.match(recorded, /model batch and webhook kinds are checked config only until B10/u)
  const plain = await compile('flows/slow.ts', 'SlowDefault', { config: {} })
  const set = await compile('flows/slow.ts', 'SlowDefault', { config: changed })
  assert.equal(JSON.stringify(set), JSON.stringify(plain))
  assert.doesNotMatch(JSON.stringify(set), /"(webhook|modelBatch)"|\b1w\b|\b2d\b/u)
})

// @obligation AC-30
void test('AC-30: no outside-service wait exists, so no parked webhook step is compiled (waitFor resumes only on a local event and has no deadline)', async () => {
  const set = await compile('flows/slow.ts', 'SlowDefault', { config: changed })
  const kinds = new Set(set.steps.map((step) => step.kind))
  assert.equal(kinds.has('waitFor'), false)
  const buildPlan = readFileSync(join(repo, 'packages/baori/src/compile/build-plan.ts'), 'utf8')
  assert.doesNotMatch(buildPlan, /deadlines\??\.(webhook|modelBatch)/u)
})
