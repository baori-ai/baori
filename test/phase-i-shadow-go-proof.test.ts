import assert from 'node:assert/strict'
import { test } from 'node:test'

import { goTests } from './phase-i/go-proof.js'

// @obligation AC-101
void test('AC-101: shadow mode replays, sends nothing, keeps answers in their erase part and stops at the ceiling', () => {
  const shadow = goTests('./internal/shadow/', '^TestAC101')
  assert.ok(shadow.ok, shadow.output)
  const erase = goTests('./cmd/guard/', '^TestAC101TheGuardRegistersShadowAnswers')
  assert.ok(erase.ok, erase.output)
})

// @obligation AC-102
void test('AC-102: with the shadow flag left at its default, shadow mode does not run', () => {
  const shadow = goTests('./internal/shadow/', '^TestAC102')
  assert.ok(shadow.ok, shadow.output)
})
