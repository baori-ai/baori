import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { defChecker } from '../src/pinning/fixtures.js'
import { protocolChecker } from '../src/pinning/protocol.js'
import { PRE_LAUNCH_VERSION, sha256Of } from '../src/pinning/schema-versions.js'

type Json = Record<string, unknown>
const text = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const read = (path: string): Json => JSON.parse(text(path)) as Json
const rows = read('schema-versions.json') as Record<string, Json | undefined>

const seamSchemas = [
  'protocol/observed-state.json',
  'protocol/sync-reply.json',
  'protocol/sync-call.json',
  'location-upload.json',
]
const reportFields = [
  'refused_releases',
  'approvals',
  'audit_confirmation',
  'asleep_at',
  'settings_schema_version',
]
const observed = read('conformance/samples/observed-state-egret-asks.json')
const reply = read('conformance/samples/sync-reply-audit.json')
const audit = reply.audit as Json & { events: Json[] }
const company = String(audit.company)

const keysOf = (schema: Json, ...path: string[]): string[] => {
  let node: Json = schema
  for (const step of path) node = node[step] as Json
  return Object.keys(node)
}

// @obligation AC-0
void test('AC-0: the seam schemas stay at the pre-launch version, their sha256 rows match and their marks are kept', () => {
  for (const name of seamSchemas) {
    const bytes = text(`schema/${name}`)
    assert.equal((JSON.parse(bytes) as Json)['x-baori-contract-version'], PRE_LAUNCH_VERSION, name)
    const row = rows[name]
    assert.ok(row !== undefined, `${name} has a row`)
    assert.equal(row.version, PRE_LAUNCH_VERSION, name)
    assert.equal(row.sha256, sha256Of(bytes), `${name} sha256 row`)
    assert.equal(row.mark, 'published', `${name} keeps its published mark`)
  }
})

// @obligation AC-0
void test('AC-0: observed-state and the sync-call report carry exactly the frozen seam fields, optional and bounded', () => {
  const schema = read('schema/protocol/observed-state.json')
  for (const field of reportFields) {
    assert.ok(keysOf(schema, 'properties').includes(field), field)
    assert.ok(!(schema.required as string[]).includes(field), `${field} is optional`)
  }
  assert.ok(keysOf(schema, '$defs', 'trustPolicy', 'properties').includes('expires_at'))
  const props = schema.properties as Record<string, Json>
  assert.equal(props.refused_releases?.maxItems, 32)
  assert.equal(props.approvals?.maxItems, 64)
  const defs = schema.$defs as Record<string, Json>
  assert.deepEqual(keysOf(defs, 'refusedRelease', 'properties'), [
    'release',
    'environment',
    'code',
    'at',
  ])
  assert.deepEqual(keysOf(defs, 'approvalDetail', 'properties'), [
    'agent',
    'risk',
    'asked_roles',
    'due_at',
    'status',
  ])
  const call = read('schema/protocol/sync-call.json')
  const report = keysOf(call, '$defs', 'report', 'properties')
  for (const field of reportFields) assert.ok(report.includes(field), `report mirrors ${field}`)
})

// @obligation AC-0
void test('AC-0: the sync-reply audit block mirrors Egret AuditBatch and caps events at 500', () => {
  const schema = read('schema/protocol/sync-reply.json')
  const block = (schema.properties as Json).audit as Json
  assert.deepEqual(keysOf(block, 'properties'), [
    'contract_version',
    'answer',
    'company',
    'first_sequence',
    'last_sequence',
    'settings_version',
    'events',
  ])
  assert.equal(((block.properties as Json).events as Json).maxItems, 500)
  assert.ok(!(schema.required as string[]).includes('audit'))
  const check = protocolChecker('sync-reply', 'writer')
  const [first] = audit.events
  assert.equal(check({ ...reply, audit: { ...audit, events: [{ ...first, extra: 1 }] } }), false)
})

// @obligation AC-0
void test('AC-0: the pass samples validate as writer and reader, and the audit sample is a correct hash chain', () => {
  for (const mode of ['writer', 'reader'] as const) {
    const check = protocolChecker('observed-state', mode)
    assert.ok(check(observed), JSON.stringify(check.errors))
    const replyCheck = protocolChecker('sync-reply', mode)
    assert.ok(replyCheck(reply), JSON.stringify(replyCheck.errors))
  }
  let previous = createHash('sha256').update(`egret-audit-genesis:${company}`).digest('hex')
  for (const one of audit.events) {
    const { hash } = one
    const hashed = Object.entries(one).filter(([key]) => key !== 'ulid' && key !== 'hash')
    const fields = { ...Object.fromEntries(hashed), company, previous_hash: previous }
    const canonical = JSON.stringify(fields, Object.keys(fields).sort())
    assert.equal(one.previous_hash, previous)
    assert.equal(hash, createHash('sha256').update(canonical).digest('hex'))
    previous = hash
  }
  const confirmation = observed.audit_confirmation as Json
  assert.equal(confirmation.last_hash, previous)
})

// @obligation AC-0
void test('AC-0: the fail sample naming a person in asked_roles is refused, and so are lists past their cap', () => {
  const check = protocolChecker('observed-state', 'writer')
  assert.equal(
    check(read('conformance/samples/fail/observed-state-approval-naming-a-person.json')),
    false,
  )
  const approval = (observed.approvals as Json[])[0] ?? {}
  assert.equal(check({ ...observed, approvals: Array(65).fill(approval) }), false)
  const refused = (observed.refused_releases as Json[])[0] ?? {}
  assert.equal(check({ ...observed, refused_releases: Array(33).fill(refused) }), false)
  const refusal = {
    contract_version: 'egret.audit.batch.v1',
    company,
    refused: 'audit-chain-broken',
  }
  assert.ok(check({ ...observed, audit_confirmation: refusal }))
  assert.equal(check({ ...observed, audit_confirmation: { ...refusal, refused: 'other' } }), false)
  const empty = { ...audit, answer: 'empty', first_sequence: null, last_sequence: null, events: [] }
  const replyCheck = protocolChecker('sync-reply', 'writer')
  assert.ok(replyCheck({ ...reply, audit: empty }), JSON.stringify(replyCheck.errors))
  const many = { ...audit, events: Array(501).fill(audit.events[0]) }
  assert.equal(replyCheck({ ...reply, audit: many }), false)
})

// @obligation AC-0
void test('AC-0: location-upload carries the gate deploy route with the desired-upload body and the gate codes', () => {
  const doc = read('schema/location-upload.json')
  const paths = doc.paths as Json
  const deploy = paths['/_baori/v1/locations/{location}/environments/{environment}/desired'] as Json
  const route = deploy.put as Json
  const body = (route.requestBody as Json).content as Json
  assert.deepEqual(Object.keys(body), ['application/vnd.baori.desired-upload.v1+json'])
  const codes = Object.values(route.responses as Record<string, Json>).flatMap(
    (answer) => (answer['x-baori-refusals'] as string[] | undefined) ?? [],
  )
  for (const code of [
    'location-role-missing',
    'location-role-refused',
    'location-driver-failed',
    'location-environment-not-attached',
    'location-environment-shared',
    'gate-image-key-missing',
    'gate-pin-limit',
    'gate-image-key-wrong',
    'desired-other-location',
  ]) {
    assert.ok(codes.includes(code), code)
  }
  const refusal = defChecker('location-upload', 'Refusal', 'writer')
  for (const code of codes) assert.ok(refusal({ code, sentence: 'x' }), code)
})
