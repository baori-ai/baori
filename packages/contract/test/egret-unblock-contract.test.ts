// @obligation AC-00 AC-01 AC-02
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkConfigUpload,
  checkEnrolRequest,
  checkLocationRequest,
  checkLocationUpload,
  checkVerified,
  checkViewLink,
  readEnrolRequest,
  readLocationRequest,
  readViewLink,
  schemaVersions,
  sha256Of,
  verifiedFormat,
} from '../src/index.js'
import { defChecker } from '../src/pinning/fixtures.js'
import { protocolChecker } from '../src/pinning/protocol.js'
import { PRE_LAUNCH_VERSION } from '../src/pinning/schema-versions.js'

type Json = Record<string, unknown>
const text = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')
const read = (path: string): Json => JSON.parse(text(path)) as Json

const observedWriter = protocolChecker('observed-state', 'writer')
const observedReader = protocolChecker('observed-state', 'reader')
const replyWriter = protocolChecker('sync-reply', 'writer')
const replyReader = protocolChecker('sync-reply', 'reader')

const identity = read('conformance/samples/observed-state-server-identity.json')
const digest = `sha256:${'7'.repeat(64)}`

const without = (value: Json, ...keys: string[]): Json =>
  Object.fromEntries(Object.entries(value).filter(([key]) => !keys.includes(key)))

const envelope = (payloadType: string): Json => ({
  payloadType,
  payload: 'eyJleGFtcGxlIjp0cnVlfQ==',
  signatures: [{ keyid: 'k', sig: 'MEUCIQ==' }],
})

// @obligation AC-00
void test('AC-00: observed state accepts server_origin, server_name, counts.environments and a failed-progress code in writer and reader', () => {
  for (const check of [observedWriter, observedReader]) {
    assert.equal(check(identity), true, JSON.stringify(check.errors))
    assert.equal(check(without(identity, 'server_name')), true, 'the origin alone is enough')
    assert.equal(
      check(without(identity, 'server_name', 'server_origin')),
      true,
      'both are optional',
    )
    for (const origin of [
      'https://runtime.acme-shop.example',
      'https://runtime.acme-shop.example:8443',
      'http://localhost:8080',
    ]) {
      assert.equal(check({ ...identity, server_origin: origin }), true, origin)
    }
  }
  const counts = (identity.trust_policy as { counts: Json }).counts
  assert.equal(counts.environments, 3)
  const failed = (identity.progress as Json[]).find((one) => one.stage === 'failed')
  assert.equal(failed?.code, 'desired-old-sequence')
})

// @obligation AC-00
void test('AC-00: counts.people is described as distinct strict presence key-holders, and counts.environments is optional', () => {
  const schema = read('schema/protocol/observed-state.json')
  const counts = (((schema.$defs as Json).trustPolicy as Json).properties as { counts: Json })
    .counts
  const props = counts.properties as Record<string, { description?: string }>
  assert.match(
    props.people?.description ?? '',
    /Distinct persons holding at least one strict presence key/,
  )
  assert.ok(props.environments !== undefined)
  assert.equal((counts.required as string[]).includes('environments'), false)
  assert.equal(schema.additionalProperties, false)
  const old = read('conformance/samples/observed-state-policy-counts.json')
  assert.equal(observedWriter(old), true, 'a state without counts.environments still passes')
})

// @obligation AC-00
void test('AC-00: an origin with a path, a bad server_name, a failed progress without a code and an extra field are refused', () => {
  const fail = read('conformance/samples/fail/observed-state-origin-with-path.json')
  assert.equal(observedWriter(fail), false)
  assert.equal(observedReader(fail), false)
  for (const origin of [
    'https://runtime.acme-shop.example/',
    'https://runtime.acme-shop.example/baori',
    'https://runtime.acme-shop.example?x=1',
    'https://user@runtime.acme-shop.example',
    'http://runtime.acme-shop.example',
    'ftp://runtime.acme-shop.example',
    '',
  ]) {
    assert.equal(observedWriter({ ...identity, server_origin: origin }), false, origin)
    assert.equal(observedReader({ ...identity, server_origin: origin }), false, origin)
  }
  for (const name of ['', 'runtime acme', 'a/b', 'x'.repeat(129)]) {
    assert.equal(observedWriter({ ...identity, server_name: name }), false, name)
  }
  const nameOnly = without(identity, 'server_origin')
  assert.equal(observedWriter(nameOnly), false, 'server_name needs server_origin')
  assert.equal(observedReader(nameOnly), false, 'server_name needs server_origin')
  const progress = (stage: string, code?: string): Json[] => [
    {
      environment: 'staging',
      release_digest: digest,
      stage,
      ...(code === undefined ? {} : { code }),
    },
  ]
  assert.equal(observedWriter({ ...identity, progress: progress('failed') }), false)
  assert.equal(observedReader({ ...identity, progress: progress('failed') }), false)
  assert.equal(observedWriter({ ...identity, progress: progress('failed', '') }), false)
  assert.equal(observedWriter({ ...identity, progress: progress('live', 'x') }), false)
  assert.equal(observedWriter({ ...identity, progress: progress('live') }), true)
  assert.equal(observedWriter({ ...identity, extra: true }), false)
  const counts = (identity.trust_policy as { counts: Json }).counts
  const policy = { ...(identity.trust_policy as Json), counts: { ...counts, environments: -1 } }
  assert.equal(observedWriter({ ...identity, trust_policy: policy }), false)
})

// @obligation AC-01
void test('AC-01: enrol-request takes the same optional server_origin and server_name pair as observed state', () => {
  const pass = read('conformance/enrol-request/pass/origin-and-name.json')
  assert.ok(checkEnrolRequest(pass).ok)
  assert.ok(readEnrolRequest(pass).ok)
  const bare = read('conformance/enrol-request/pass/no-identity.json')
  assert.ok(checkEnrolRequest(bare).ok, 'a server with no public origin still enrols')
  assert.ok(checkEnrolRequest({ ...bare, server_origin: 'https://runtime.acme-shop.example' }).ok)
  const withPath = read('conformance/enrol-request/fail/origin-with-path.json')
  assert.equal(checkEnrolRequest(withPath).ok, false)
  assert.equal(readEnrolRequest(withPath).ok, false)
  const nameOnly = read('conformance/enrol-request/fail/name-without-origin.json')
  assert.equal(checkEnrolRequest(nameOnly).ok, false)
  assert.equal(readEnrolRequest(nameOnly).ok, false)
  assert.equal(checkEnrolRequest({ ...bare, secret: 'x' }).ok, false)
  const enrol = read('schema/enrol-request.json').properties as Record<string, Json>
  const observed = (read('schema/protocol/observed-state.json').$defs ?? {}) as Record<string, Json>
  assert.equal(enrol.server_origin?.pattern, observed.serverOrigin?.pattern)
  assert.equal(enrol.server_origin?.maxLength, observed.serverOrigin?.maxLength)
  assert.equal(enrol.server_name?.pattern, observed.serverName?.pattern)
})

// @obligation AC-02
void test('AC-02: view-link purposes are names, compare and samples, and a changes link is refused', () => {
  for (const name of ['names', 'compare', 'samples']) {
    const link = read(`conformance/view-link/pass/${name}.json`)
    assert.ok(checkViewLink(link).ok, name)
    assert.ok(readViewLink(link).ok, name)
  }
  const retired = read('conformance/view-link/fail/changes-purpose-retired.json')
  assert.equal(retired.purpose, 'changes')
  assert.equal(checkViewLink(retired).ok, false)
  assert.equal(readViewLink(retired).ok, false)
  const purpose = (read('schema/view-link.json').properties as Record<string, Json>).purpose
  assert.deepEqual(purpose?.enum, ['names', 'compare', 'samples'])
})

// @obligation AC-02
void test('AC-02: config-upload is the road PUT /_baori/v1/environments/{environment}/config with its refusals and answer', () => {
  const doc = read('schema/config-upload.json')
  const paths = doc.paths as Record<string, { put: Json }>
  assert.deepEqual(Object.keys(paths), ['/_baori/v1/environments/{environment}/config'])
  const put = paths['/_baori/v1/environments/{environment}/config']?.put ?? {}
  assert.equal((put.requestBody as Json)['x-baori-max-body-bytes'], 262144)
  const responses = put.responses as Record<string, Json>
  const codes = Object.values(responses).flatMap(
    (one) => (one['x-baori-refusals'] as string[] | undefined) ?? [],
  )
  for (const code of [
    'config-sequence-stale',
    'config-not-owner',
    'config-chain-broken',
    'config-unfit',
    'signer-not-trusted',
    'body-too-large',
    'too-many-uploads',
  ]) {
    assert.ok(codes.includes(code), code)
  }
  const refusal = defChecker('config-upload', 'Refusal', 'writer')
  assert.deepEqual(
    ((((doc.components as Json).schemas as Json).Refusal as Json).properties as { code: Json }).code
      .enum,
    codes,
  )
  assert.ok(refusal({ code: 'config-invalid', sentence: 'x', detail_code: 'settings-secret' }))
  assert.equal(refusal({ code: 'chain-refused', sentence: 'x' }), false)
  const answer = defChecker('config-upload', 'ConfigAnswer', 'writer')
  const applied = {
    state: 'applied',
    agent: 'refunds',
    environment: 'staging',
    sequence: 3,
    digest,
  }
  assert.ok(answer(applied))
  assert.ok(answer({ ...applied, state: 'already-applied' }))
  assert.equal(answer({ ...applied, state: 'queued' }), false)
  const pass = read('conformance/config-upload/pass/signed-config.json')
  assert.ok(checkConfigUpload(pass).ok)
  assert.equal(checkConfigUpload({ ...pass, content_length: 262145 }).ok, false)
  assert.equal(checkConfigUpload({ ...pass, content_type: 'application/json' }).ok, false)
})

// @obligation AC-02
void test('AC-02: location-request and location-upload pass their fixtures, and key material is refused', () => {
  const request = read('conformance/location-request/pass/staging-and-production.json')
  assert.ok(checkLocationRequest(request).ok)
  assert.ok(readLocationRequest(request).ok)
  for (const name of ['memory-key-in-request', 'memory-key-in-environment']) {
    const bad = read(`conformance/location-request/fail/${name}.json`)
    assert.equal(checkLocationRequest(bad).ok, false, name)
    assert.equal(readLocationRequest(bad).ok, false, `${name}: a reader refuses key material too`)
  }
  for (const field of ['secret', 'password', 'token', 'credential', 'private_key']) {
    assert.equal(readLocationRequest({ ...request, [field]: 'x' }).ok, false, field)
  }
  const upload = read('conformance/location-upload/pass/attach-environment.json')
  assert.ok(checkLocationUpload(upload).ok)
  assert.ok(checkLocationUpload(read('conformance/location-upload/pass/create-location.json')).ok)
  assert.equal(
    checkLocationUpload(read('conformance/location-upload/fail/memory-key-in-request.json')).ok,
    false,
  )
  const answer = defChecker('location-upload', 'LocationAnswer', 'writer')
  const readAnswer = defChecker('location-upload', 'LocationAnswer', 'reader')
  const made = {
    location: 'eu-main',
    environment: 'staging',
    resources: [
      { kind: 'execution-role', name: 'baori-staging-run' },
      { kind: 'secrets-path', name: 'baori/baori-acme-staging-1f2e3d4c' },
      { kind: 'queue', name: 'baori-staging-runs' },
      { kind: 'dead-letter-queue', name: 'baori-staging-runs-dlq' },
    ],
  }
  assert.ok(answer(made))
  assert.equal(answer({ ...made, memory_key: 'c2VjcmV0' }), false)
  assert.equal(
    readAnswer({ ...made, memory_key: 'c2VjcmV0' }),
    false,
    'the answer never carries a memory key',
  )
  const arn = { kind: 'secrets-path', name: 'arn:aws:secretsmanager:eu-west-1:1:secret:baori/x' }
  assert.equal(answer({ ...made, resources: [arn] }), false, 'never an ARN')
  const doc = read('schema/location-upload.json')
  assert.deepEqual(Object.keys(doc.paths as Json).sort(), [
    '/_baori/v1/locations/{location}',
    '/_baori/v1/locations/{location}/environments/{environment}',
    '/_baori/v1/locations/{location}/environments/{environment}/desired',
  ])
})

// @obligation AC-02
void test('AC-02: verified test_key_help is the connector definition, at most 500 characters', () => {
  const entry = {
    name: '@baori/connector-notes',
    version: '1.0.0',
    source: { kind: 'repository' },
    content: digest,
    suite: 1,
    result: 'pass',
    hosts: ['api.notes.example'],
    scopes: [],
    tools: {},
  }
  const file = (more: Json): unknown => ({
    format: verifiedFormat,
    packages: [{ ...entry, ...more }],
  })
  assert.ok(checkVerified(file({})).ok)
  assert.ok(checkVerified(file({ test_key_help: 'Make a test key in the vendor dashboard.' })).ok)
  assert.ok(checkVerified(file({ test_key_help: 'a'.repeat(500) })).ok)
  assert.equal(checkVerified(file({ test_key_help: 'a'.repeat(501) })).ok, false)
  assert.equal(checkVerified(file({ test_key_help: '' })).ok, false)
  assert.equal(checkVerified(file({ test_key_help: '<b>bold</b>' })).ok, false)
  const verified = read('schema/verified.json')
  const props = ((verified.$defs as Json).verifiedEntry as Json).properties as Record<string, Json>
  assert.equal(props.test_key_help?.$ref, 'connector.json#/properties/test_key_help')
})

// @obligation AC-02
void test('AC-02: sync-reply carries an optional bounded licences[], and desired or config beside it is refused', () => {
  const sample = read('conformance/samples/sync-reply-licences.json')
  assert.equal(replyWriter(sample), true, JSON.stringify(replyWriter.errors))
  assert.equal(replyReader(sample), true)
  assert.equal(replyWriter(read('conformance/samples/sync-reply.json')), true)
  const licence = envelope('application/vnd.baori.licence.v1+json')
  assert.equal(replyWriter({ ...sample, licences: [] }), false)
  assert.equal(
    replyWriter({ ...sample, licences: Array.from({ length: 65 }, () => licence) }),
    false,
  )
  assert.equal(
    replyWriter({ ...sample, licences: Array.from({ length: 64 }, () => licence) }),
    true,
  )
  const desired = envelope('application/vnd.baori.c9.desired-state.v1+json')
  const config = envelope('application/vnd.baori.config-version.v1+json')
  assert.equal(replyWriter({ ...sample, desired }), false)
  assert.equal(replyWriter({ ...sample, config }), false)
  assert.equal(replyWriter({ ...sample, config_version: config }), false)
})

// @obligation AC-02
void test('AC-02: schema-versions sha rows match with no version bump', () => {
  const added = ['enrol-request', 'config-upload', 'location-request', 'location-upload']
  const changed = ['protocol/observed-state', 'protocol/sync-reply', 'view-link', 'verified']
  for (const name of [...changed, ...added].map((one) => `${one}.json`)) {
    const raw = text(`schema/${name}`)
    assert.equal((JSON.parse(raw) as Json)['x-baori-contract-version'], PRE_LAUNCH_VERSION, name)
    const row = schemaVersions[name]
    assert.ok(row !== undefined, name)
    assert.equal(row.version, PRE_LAUNCH_VERSION, name)
    assert.equal(row.sha256, sha256Of(raw), name)
    if (added.includes(name.replace(/\.json$/u, ''))) assert.equal(row.mark, 'published', name)
  }
})
