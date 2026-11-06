import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { explainSteps } from '../packages/contract/src/explain.js'
import type { Plan } from '../packages/contract/src/types.js'
import { sentencesOf } from '../packages/view/src/diagram/explain.js'
import { bin, shop } from './cli-harness.js'
import { requireFreshDist } from './worker-harness.js'

const planFile = join(shop, '.baori/plans/refund.json')

const built = (): Plan => {
  requireFreshDist()
  execFileSync(process.execPath, [bin, 'build'], { cwd: shop, stdio: 'ignore' })
  return JSON.parse(readFileSync(planFile, 'utf8')) as Plan
}

void test('AC-35: baori explain refund prints the example in flow order and exits 0', () => {
  const plan = built()
  const result = spawnSync(process.execPath, [bin, 'explain', 'refund'], {
    cwd: shop,
    encoding: 'utf8',
  })
  assert.equal(result.status, 0)
  const titles = explainSteps(plan).flatMap(({ title }) => (title === undefined ? [] : [title]))
  let from = 0
  for (const title of titles) {
    const at = result.stdout.indexOf(title, from)
    assert.ok(at >= from, title)
    from = at
  }
})

void test('AC-36: the view and the CLI read the same sentences from the one function', () => {
  const plan = built()
  const paragraph = spawnSync(process.execPath, [bin, 'explain', 'refund'], {
    cwd: shop,
    encoding: 'utf8',
  }).stdout.trim()
  assert.equal(paragraph, `${[...sentencesOf(plan).values()].join('. ')}.`)
})

void test('AC-35: an agent with no plan exits 1 with its sentence and calls nothing', () => {
  const result = spawnSync(process.execPath, [bin, 'explain', 'nobody'], {
    cwd: shop,
    encoding: 'utf8',
    env: { ...process.env, HTTP_PROXY: 'http://127.0.0.1:1', HTTPS_PROXY: 'http://127.0.0.1:1' },
  })
  assert.equal(result.status, 1)
  assert.match(result.stderr, /There is no built plan for nobody/)
})
