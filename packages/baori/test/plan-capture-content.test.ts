import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkPlan, explain } from '@baori/contract'

import { compileWithWarnings } from '../src/compile/compile-agent.js'
import { copyOf } from './cli-support.js'
import { refundPlan } from './model-support.js'

void test('AC-16: a plan may carry captureContent as a boolean, absent meaning off', () => {
  const plan = refundPlan()
  assert.equal(plan.captureContent, undefined)
  for (const value of [true, false]) {
    const checked = checkPlan({ ...plan, captureContent: value })
    assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  }
  assert.equal(checkPlan({ ...plan, captureContent: 'yes' }).ok, false)
})

void test('AC-16: the build compiles the agent data.captureContent into the plan, off by default', async () => {
  const off = await inCopy(
    async (root) => (await compileWithWarnings({ root, agent: 'alpha' })).plan,
  )
  assert.equal((off as { captureContent?: boolean }).captureContent, undefined)
  const on = await inCopy(async (root) => {
    const yaml = join(root, 'app/agents/alpha/agent.yaml')
    writeFileSync(yaml, `${readFileSync(yaml, 'utf8')}data:\n  captureContent: true\n`)
    return (await compileWithWarnings({ root, agent: 'alpha' })).plan
  })
  assert.equal((on as { captureContent?: boolean }).captureContent, true)
})

async function inCopy<T>(body: (root: string) => Promise<T>): Promise<T> {
  const copy = copyOf('cli-shop')
  try {
    return await body(copy.root)
  } finally {
    copy.drop()
  }
}
