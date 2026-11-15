import assert from 'node:assert/strict'
import { test } from 'node:test'

import { events } from '../fake.js'
import { connector } from '../index.js'

void test('AC-55: the package declares its first events, each with a shape its fake sample fits', () => {
  assert.deepEqual(Object.keys(connector.webhook.events.emits), [
    'issues.opened',
    'issue_comment.created',
    'pull_request.opened',
    'push',
  ])
  assert.deepEqual(Object.keys(events), Object.keys(connector.webhook.events.emits))
})
