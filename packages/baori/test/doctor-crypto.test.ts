import assert from 'node:assert/strict'
import { test } from 'node:test'

import { cryptoWarnings, nodeHasMlDsa } from '../src/cli/doctor/doctor-crypto.js'

const now = new Date('2026-12-08T10:00:00Z')
const accepted = (endDate: string) => ({
  stillAccepted: [{ job: 'sealing' as const, algorithm: 'aes-128-gcm', endDate }],
  keys: [],
})
const key = (overdue: boolean) => ({
  stillAccepted: [],
  keys: [
    {
      purpose: 'memory-seal' as const,
      keyId: 'm1',
      algorithm: 'aes-256-gcm',
      generation: 'g1',
      validFrom: '2026-01-01T00:00:00Z',
      announceAt: null,
      validTo: null,
      nextChangeDue: null,
      overdue,
    },
  ],
})

// @obligation AC-52
void test('AC-52 a probe without ML-DSA warns in one sentence naming the fix', () => {
  const [w = '', ...more] = cryptoWarnings({ probe: () => false, now })
  assert.equal(more.length, 0)
  assert.match(w, /OpenSSL is below 3\.5.*update Node/)
  assert.equal(w.split('. ').length, 1)
  assert.deepEqual(cryptoWarnings({ probe: () => true, now }), [])
  assert.equal(typeof nodeHasMlDsa(), 'boolean')
})

// @obligation AC-52
void test('AC-52 an end date 30 days ahead warns and 31 days ahead stays quiet', () => {
  const at30 = cryptoWarnings({ probe: () => true, report: accepted('2027-01-07'), now })
  assert.equal(at30.length, 1)
  assert.match(at30[0] ?? '', /ends on 2027-01-07.*move whatever uses it/)
  assert.deepEqual(cryptoWarnings({ probe: () => true, report: accepted('2027-01-08'), now }), [])
  assert.equal(cryptoWarnings({ probe: () => true, report: accepted('2026-11-01'), now }).length, 1)
})

// @obligation AC-52
void test('AC-52 an overdue key change warns and one on time does not', () => {
  const [w = ''] = cryptoWarnings({ probe: () => true, report: key(true), now })
  assert.match(w, /memory-seal key m1 is overdue.*start the key change/)
  assert.deepEqual(cryptoWarnings({ probe: () => true, report: key(false), now }), [])
})

// @obligation AC-52
void test('AC-52 a key folder on the container layer warns and a kept folder or other store does not', () => {
  const store = (backend: 'filestore' | 'awssm' | 'memory', persistent: boolean) => ({
    stillAccepted: [],
    keys: [],
    keyStore: { backend, persistent },
  })
  const [w = ''] = cryptoWarnings({ probe: () => true, report: store('filestore', false), now })
  assert.match(w, /key folder.*writable layer.*mount a volume/)
  assert.deepEqual(cryptoWarnings({ probe: () => true, report: store('filestore', true), now }), [])
  assert.deepEqual(cryptoWarnings({ probe: () => true, report: store('awssm', true), now }), [])
})
