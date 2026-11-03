import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkPlan, explain } from '@baori/contract'
import { compileShop, lineDiff } from './fixtures/project.js'

const target = fileURLToPath(
  new URL('../../../packages/contract/examples/refund/plan.json', import.meta.url),
)

void test('the refund agent compiles to the bytes of the example plan (AC-1, AC-2)', async () => {
  const plan = await compileShop('refund')
  const want = readFileSync(target, 'utf8')
  const got = JSON.stringify(plan, null, 2)
  assert.ok(got === want, `the compiled plan differs from plan.json:\n${lineDiff(want, got)}`)
})

void test('the compiled refund plan passes checkPlan (AC-2)', async () => {
  const checked = checkPlan(await compileShop('refund'))
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
})

void test('the inlined fraud check equals the one compiled alone (AC-11)', async () => {
  const refund = await compileShop('refund')
  const alone = await compileShop('fraud-check')
  const inline = refund.steps.find((step) => step.kind === 'agent')
  assert.ok(inline?.kind === 'agent')
  const { namespace, budget, onFailed, ...rest } = alone
  assert.deepEqual([namespace, budget, onFailed], ['com.acme', undefined, undefined])
  assert.equal(JSON.stringify(inline.plan), JSON.stringify(rest))
})
