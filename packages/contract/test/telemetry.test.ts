import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

import { checkConnections, checkPlan, explain } from '../src/index.js'

const read = (path: string): Record<string, unknown> =>
  JSON.parse(readFileSync(new URL(`../examples/${path}`, import.meta.url), 'utf8')) as Record<
    string,
    unknown
  >

void test('AC-17: the otlp connection example passes with its auth header read through env only', () => {
  const traces = read('connections/connections-otlp.json')
  const result = checkConnections(traces)
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.doesNotMatch(JSON.stringify(traces), /Basic |Bearer /u)
})

void test('AC-16: the plan carries captureContent as a boolean only', () => {
  const plan = read('refund/plan.json')
  for (const value of [true, false]) {
    const result = checkPlan({ ...plan, captureContent: value })
    assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  }
  assert.equal(checkPlan({ ...plan, captureContent: 'on' }).ok, false)
})
