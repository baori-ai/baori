import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { protocolChecker } from '../src/pinning/protocol.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const observed = (value: unknown): boolean => protocolChecker('observed-state', 'writer')(value)
const observedReader = (value: unknown): boolean =>
  protocolChecker('observed-state', 'reader')(value)

const digest = `sha256:${'c'.repeat(64)}`
const blocks: Json = {
  limits: { max_environments: 3, environments: 2 },
  removals_pending: { count: 1, earliest_final_at: 1795000000 },
  fix_it: [{ environment: 'staging', failed_tries: 2 }],
  test_envs: [
    {
      environment: 'staging',
      held_today: 3,
      runs_today: 812,
      ceiling: 1000,
      state: 'warning',
      first_contact: [{ connection: 'c-7f3a', held: 1, code: 'first-contact-held' }],
    },
  ],
  progress: [
    { environment: 'staging', release_digest: digest, stage: 'received' },
    { environment: 'production', release_digest: digest, stage: 'live' },
  ],
  statement: { sequence: 9, digest, applied_at: 1795000100 },
  c9_refused: { fields: 1, statements: 0, key_rotations: 0 },
}

// @obligation UE-04
// @obligation AC-6
void test('UE-04 AC-6: observed state holds the new blocks with counts, fixed enums and opaque ids', () => {
  const sample = read('conformance/samples/observed-state.json')
  assert.equal(observed(sample), true)
  assert.equal(observed({ ...sample, ...blocks }), true)
  for (const stage of [
    'received',
    'building',
    'installing',
    'starting',
    'testing',
    'live',
    'failed',
  ]) {
    const code = stage === 'failed' ? { code: 'desired-old-sequence' } : {}
    const progress = [{ environment: 'staging', release_digest: digest, stage, ...code }]
    assert.equal(observed({ ...sample, progress }), true, stage)
  }
  for (const state of ['ok', 'warning', 'paused']) {
    const envs = blocks.test_envs as Json[]
    assert.equal(observed({ ...sample, test_envs: [{ ...envs[0], state }] }), true, state)
  }
})

// @obligation UE-04
// @obligation AC-6
void test('UE-04 AC-6: observed state fails with a name, an email or a free-text code', () => {
  const sample = { ...read('conformance/samples/observed-state.json'), ...blocks }
  const envs = blocks.test_envs as Json[]
  const env = envs[0] ?? {}
  const contact = (env.first_contact as Json[])[0] ?? {}
  const bad: Record<string, Json> = {
    'an email as a connection': {
      test_envs: [{ ...env, first_contact: [{ ...contact, connection: 'qa.lead@acme-shop.com' }] }],
    },
    'a free-text code': {
      test_envs: [{ ...env, first_contact: [{ ...contact, code: 'held because it is new' }] }],
    },
    'a name beside the count': {
      fix_it: [{ environment: 'staging', failed_tries: 1, person: 'Ann' }],
    },
    'an unknown stage': {
      progress: [{ environment: 'staging', release_digest: digest, stage: 'done' }],
    },
    'an unknown state': { test_envs: [{ ...env, state: 'stopped' }] },
    'a person in removals': { removals_pending: { count: 1, earliest_final_at: 1, person: 'Ann' } },
    'a name as an environment': { fix_it: [{ environment: 'Ann Smith', failed_tries: 1 }] },
    'a count as a string': { limits: { max_environments: '3', environments: 2 } },
    'a ceiling over 1000': { test_envs: [{ ...env, ceiling: 1001 }] },
    'a refused reason': {
      c9_refused: { fields: 1, statements: 0, key_rotations: 0, why: 'calls' },
    },
  }
  for (const [why, change] of Object.entries(bad)) {
    assert.equal(observed({ ...sample, ...change }), false, why)
  }
})

// @obligation EF-01
void test('EF-01 AC-11: the writer refuses the retired ai_mark block, and the reader still reads an rc.1 document', () => {
  const sample = read('conformance/samples/observed-state.json')
  const rc1 = { ...sample, ai_mark: [{ environment: 'production', releases_by_ai: 4 }] }
  assert.equal(observed(rc1), false)
  assert.equal(observedReader(rc1), true)
  const schema = read('schema/protocol/observed-state.json')
  assert.equal((schema.$defs as Json).aiMark, undefined)
})
