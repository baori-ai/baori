import assert from 'node:assert/strict'
import { test } from 'node:test'

import { PROTOCOL_VERSION, TOOL_NAMES } from '../src/index.js'

// @obligation UE-08
void test('UE-08: the MCP names its six tools and its protocol version', () => {
  assert.deepEqual(
    [...TOOL_NAMES],
    ['status', 'release', 'rollback', 'fix_it', 'fix_it_tries', 'run_log'],
  )
  assert.equal(PROTOCOL_VERSION, '2025-06-18')
})
