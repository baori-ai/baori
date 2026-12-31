import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkApprovers } from '../src/index.js'

void test('AC-154: an approvers file keeps where approval emails go apart from who a user id names', () => {
  const mailed = (address: unknown): unknown => ({
    format: 1,
    people: { sara: { roles: [], channels: {}, emails: { mail: address } } },
  })
  assert.equal(checkApprovers(mailed('sara@shop.example')).ok, true)
  for (const wrong of ['U01SUPPORT1', 'Sara <sara@shop.example>', 'a@b.example, c@d.example', 7]) {
    assert.equal(checkApprovers(mailed(wrong)).ok, false, String(wrong))
  }
})
