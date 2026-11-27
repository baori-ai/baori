import assert from 'node:assert/strict'
import { test } from 'node:test'

import { goTests } from './phase-i/go-proof.js'

// @obligation AC-21
// @obligation AC-22
// @obligation PI-05
void test('AC-21 AC-22: the road verifies a keyless desired state against the pinned CI identity and fails closed', () => {
  const road = goTests('./internal/egret/road/', '^TestAC2[12]')
  assert.ok(road.ok, road.output)
})
