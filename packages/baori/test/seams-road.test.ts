import assert from 'node:assert/strict'
import { test } from 'node:test'

import * as api from '../src/api.js'
import { roadError, RoadError, roadMessages, type RoadCode } from '../src/errors/road/road.js'
import { serverRecordPath } from '../src/seams/road.js'

const codes: readonly RoadCode[] = [
  'road-no-server',
  'road-no-server-id',
  'road-not-https',
  'road-redirect',
  'road-timeout',
  'road-policy-mismatch',
  'road-refused',
  'road-half-sent',
  'road-no-earlier-release',
]

// @obligation UE-08
void test('UE-08: the road has the frozen record path and one plain sentence per code', () => {
  assert.equal(serverRecordPath, '.baori/local/connected-server.json')
  assert.deepEqual(Object.keys(roadMessages).sort(), [...codes].sort())
  for (const code of codes) assert.match(roadMessages[code], /^[A-Z].*[.]$/u)
})

// @obligation UE-08
void test('UE-08: a road error carries its code, its sentence and the server code', () => {
  const plain = roadError('road-timeout')
  assert.ok(plain instanceof RoadError)
  assert.equal(plain.code, 'road-timeout')
  assert.equal(plain.message, roadMessages['road-timeout'])
  assert.equal(plain.serverCode, undefined)
  const refused = roadError('road-refused', 'No.', 'policy-stale')
  assert.equal(refused.message, 'No.')
  assert.equal(refused.serverCode, 'policy-stale')
})

// @obligation UE-08
void test('UE-08: the api surface has exactly the frozen names', () => {
  assert.deepEqual(Object.keys(api).sort(), [
    'buildGuard',
    'readServerRecord',
    'release',
    'roadClientFor',
    'rollback',
    'status',
  ])
})
