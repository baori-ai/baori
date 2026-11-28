import assert from 'node:assert/strict'
import { test } from 'node:test'

import { goTests } from './phase-i/go-proof.js'

// @obligation AC-71
void test('AC-71: the licence check follows the account state on one clock, and a closed account stops once wired', () => {
  const check = goTests('./internal/learning/licence/', '^TestAc71')
  assert.ok(check.ok, check.output)
  const wired = goTests('./cmd/guard/phasehwire/', '^TestAc71')
  assert.ok(wired.ok, wired.output)
})

// @obligation AC-72
// @obligation AC-73
void test('AC-72 AC-73: a bad licence fails closed with a next step and a missed renewal keeps working with a notice', () => {
  const check = goTests('./internal/learning/licence/', '^TestAc7[23]')
  assert.ok(check.ok, check.output)
})
