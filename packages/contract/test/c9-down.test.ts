import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { protocolNames, readProtocol } from '../src/index.js'
import { payloadTypes } from '../src/signing/index.js'
import { protocolChecker } from '../src/pinning/protocol.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json
const writes = (name: Parameters<typeof protocolChecker>[0], value: unknown): boolean =>
  protocolChecker(name, 'writer')(value)

const envelope = (payloadType: string): Json => ({
  payloadType,
  payload: 'eyJleGFtcGxlIjp0cnVlfQ==',
  signatures: [{ keyid: 'egret-statement-1', sig: 'MEUCIQ==' }],
})

/** The only documents C9 carries down to a server (AF-D164): the Egret statement and a statement-key rotation. */
const downDocuments = ['key_rotation', 'statement']

// @obligation UE-04
// @obligation AC-5
void test('UE-04 AC-5: C9 carries down only the Egret statement and key_rotation', () => {
  const reply = read('schema/protocol/sync-reply.json')
  const properties = Object.keys(reply.properties as Json)
  const documents = properties.filter((name) => {
    const node = (reply.properties as Record<string, { $ref?: string; type?: string }>)[name]
    return (node?.$ref ?? '').endsWith('#/$defs/dsseEnvelope') || node?.type === 'string'
  })
  assert.deepEqual(documents.sort(), downDocuments)
  assert.deepEqual(properties.sort(), [
    'audit',
    'contract_version',
    'dropped',
    'fast',
    'interval_seconds',
    'key_rotation',
    'licences',
    'reconcile',
    'statement',
  ])
  assert.ok(!protocolNames.includes('calls-list'), 'calls-list left C9')
  assert.ok(
    !(payloadTypes as readonly string[]).includes('application/vnd.baori.c9.calls-list.v1+json'),
  )
  assert.ok(payloadTypes.includes('application/vnd.baori.c9.egret-statement.v1+json'))
})

// @obligation UE-04
// @obligation AC-5
void test('UE-04 AC-5: a sync reply with desired, trusted_root, a bundle, calls or snapshot fails', () => {
  const reply = read('conformance/samples/sync-reply.json')
  assert.equal(writes('sync-reply', reply), true)
  const removed: Record<string, unknown> = {
    desired: envelope('application/vnd.baori.c9.desired-state.v1+json'),
    trusted_root: envelope('application/vnd.baori.c9.trusted-root.v1+json'),
    release_bundle: 'AAAA',
    approval_bundle: 'AAAA',
    calls: envelope('application/vnd.baori.c9.sync-call.v1+json'),
    snapshot: envelope('application/vnd.baori.c9.permission-snapshot.v1+json'),
  }
  for (const [field, value] of Object.entries(removed)) {
    assert.equal(writes('sync-reply', { ...reply, [field]: value }), false, field)
  }
  assert.equal(
    writes('sync-reply', read('conformance/samples/fail/sync-reply-carrying-desired.json')),
    false,
  )
})

// @obligation UE-04
// @obligation AC-5
void test('UE-04 AC-5: an Egret statement carrying a release digest, calls or desired state fails', () => {
  const statement = read('conformance/samples/egret-statement.json')
  assert.equal(writes('egret-statement', statement), true)
  assert.equal(readProtocol('egret-statement', statement).ok, true)
  const smuggled: Record<string, unknown> = {
    release_digest: `sha256:${'b'.repeat(64)}`,
    calls: [{ caller_environment: 'staging', callee_environment: 'qa', entries: ['x'] }],
    desired: envelope('application/vnd.baori.c9.desired-state.v1+json'),
    actions: ['deploy'],
  }
  for (const [field, value] of Object.entries(smuggled)) {
    assert.equal(writes('egret-statement', { ...statement, [field]: value }), false, field)
  }
  const checkpoint = statement.audit_checkpoint as Json
  assert.equal(
    writes('egret-statement', {
      ...statement,
      audit_checkpoint: { ...checkpoint, release_digest: `sha256:${'b'.repeat(64)}` },
    }),
    false,
    'the checkpoint is closed',
  )
  const audience = statement.audience as Json
  assert.equal(
    writes('egret-statement', { ...statement, audience: { ...audience, desired: 'x' } }),
    false,
    'the audience is closed',
  )
  for (const field of ['audience', 'company_state', 'audit_checkpoint', 'nonce']) {
    const { [field]: dropped, ...rest } = statement
    assert.ok(dropped !== undefined)
    assert.equal(writes('egret-statement', rest), false, `${field} is required`)
  }
  const signIn = statement.sign_in as Json
  assert.equal(
    writes('egret-statement', { ...statement, sign_in: { ...signIn, release: 'x' } }),
    false,
    'the sign-in identity is closed',
  )
})

// @obligation UE-04
void test('UE-04: key_rotation rotates the statement key only, one key at a time', () => {
  const rotation = read('conformance/samples/key-rotation.json')
  assert.equal(writes('key-rotation', rotation), true)
  assert.equal(writes('key-rotation', { ...rotation, key_use: 'document' }), false)
  const { key_use: use, ...unnamed } = rotation
  assert.equal(use, 'egret-statement')
  assert.equal(writes('key-rotation', unnamed), false)
  const keys = rotation.keys as Json[]
  assert.equal(writes('key-rotation', { ...rotation, keys: [...keys, ...keys] }), false)
})

// @obligation UE-04
// @obligation AC-61
void test('UE-04 AC-61: desired state has no company_state, and one carrying it fails', () => {
  const schema = read('schema/protocol/desired-state.json')
  assert.ok(!Object.keys(schema.properties as Json).includes('company_state'))
  assert.ok(!(schema.required as string[]).includes('company_state'))
  const desired = read('conformance/samples/desired-state.json')
  assert.equal(writes('desired-state', desired), true)
  assert.equal(writes('desired-state', { ...desired, company_state: 'active' }), false)
  assert.match(String(schema.description), /runtime road/)
})
