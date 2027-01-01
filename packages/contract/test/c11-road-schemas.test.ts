import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkDesiredUpload,
  checkPeopleUpload,
  checkRollbackRequest,
  checkTrustedRootUpload,
  checkViewLink,
  readRollbackRequest,
  readViewLink,
  schemaVersions,
} from '../src/index.js'
import { defChecker } from '../src/pinning/fixtures.js'
import { payloadTypes } from '../src/signing/index.js'

type Json = Record<string, unknown>
const read = (path: string): Json =>
  JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) as Json

/** Each road schema, its route, its body limit and the codes it may refuse with (FR-6, FR-11). */
const roads: [string, string, number, string[]][] = [
  [
    'desired-upload',
    'PUT /_baori/v1/environments/{environment}/desired',
    1048576,
    [
      'desired-outside-policy',
      'desired-other-environment',
      'desired-other-server',
      'desired-other-location',
      'desired-old-sequence',
      'plan-limit-environments',
      'key-paused-removal',
    ],
  ],
  [
    'trusted-root-upload',
    'PUT /_baori/v1/trusted-roots/{digest}',
    1048576,
    ['root-lower-serial', 'root-expired', 'root-not-chained'],
  ],
  [
    'people-upload',
    'PUT /_baori/v1/people/{digest}',
    65536,
    ['people-not-in-policy', 'signer-not-trusted'],
  ],
  [
    'rollback-request',
    'PUT /_baori/v1/environments/{environment}/rollback',
    65536,
    [
      'signer-not-trusted',
      'rollback-not-person',
      'rollback-old-sequence',
      'rollback-stale',
      'rollback-policy-changed',
      'rollback-not-approved',
      'rollback-target-pulled',
      'rollback-expired',
      'rollback-not-serving',
    ],
  ],
  [
    'view-link',
    'POST /_baori/v1/view',
    16384,
    [
      'view-link-used',
      'view-link-expired',
      'view-link-in-query',
      'view-person-not-in-policy',
      'view-link-bad',
      'view-link-purpose-retired',
    ],
  ],
]

interface RouteFacts {
  route: string
  limit: number
  refusals: string[]
}

const factsOf = (schema: Json): RouteFacts => {
  if (schema.openapi === undefined) {
    return {
      route: String(schema['x-baori-route']),
      limit: Number(schema['x-baori-max-body-bytes']),
      refusals: schema['x-baori-refusals'] as string[],
    }
  }
  const [[path, item]] = Object.entries(schema.paths as Record<string, { put: Json }>) as [
    [string, { put: Json }],
  ]
  const put = item.put
  const responses = Object.values(put.responses as Record<string, Json>)
  return {
    route: `PUT ${path}`,
    limit: Number((put.requestBody as Json)['x-baori-max-body-bytes']),
    refusals: responses.flatMap((one) => (one['x-baori-refusals'] as string[] | undefined) ?? []),
  }
}

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8: each road schema carries its route, refusals and body limit, and is published at 1.0.0', () => {
  for (const [name, route, limit, codes] of roads) {
    const schema = read(`schema/${name}.json`)
    const facts = factsOf(schema)
    assert.equal(facts.route, route, name)
    assert.equal(facts.limit, limit, name)
    for (const code of [...codes, 'body-too-large', 'too-many-uploads'].filter(
      (one) => name !== 'view-link' || one !== 'body-too-large',
    )) {
      assert.ok(facts.refusals.includes(code), `${name} refuses with ${code}`)
    }
    assert.deepEqual(schemaVersions[`${name}.json`]?.mark, 'published', name)
    assert.equal(schemaVersions[`${name}.json`]?.version, '1.0.0', name)
  }
  for (const type of [
    'application/vnd.baori.people-document.v1+json',
    'application/vnd.baori.rollback-request.v1+json',
    'application/vnd.baori.c9.view-link.v1+json',
  ]) {
    assert.ok((payloadTypes as readonly string[]).includes(type), type)
  }
})

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8: the upload requests check the media type and the body limit before the body', () => {
  const env = {
    environment: 'staging',
    content_type: 'application/vnd.baori.desired-upload.v1+json',
  }
  assert.ok(checkDesiredUpload(env).ok)
  assert.equal(checkDesiredUpload({ ...env, content_length: 1048577 }).ok, false)
  assert.equal(checkDesiredUpload({ ...env, environment: 'Staging' }).ok, false)
  const digest = `sha256:${'a'.repeat(64)}`
  const root = { digest, content_type: 'application/vnd.dev.sigstore.trustedroot+json;version=0.1' }
  assert.ok(checkTrustedRootUpload(root).ok)
  assert.equal(checkTrustedRootUpload({ ...root, content_type: 'application/json' }).ok, false)
  const people = { digest, content_type: 'application/vnd.dev.sigstore.bundle.v0.3+json' }
  assert.ok(checkPeopleUpload(people).ok)
  assert.equal(checkPeopleUpload({ ...people, content_length: 65537 }).ok, false)
})

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8: the desired upload body carries the envelope and bundles, and nothing else', () => {
  const body = defChecker('desired-upload', 'DesiredUpload', 'writer')
  const desired = {
    payloadType: 'application/vnd.baori.c9.desired-state.v1+json',
    payload: 'eyJ4IjoxfQ==',
    signatures: [{ keyid: 'k', sig: 'MEUCIQ==' }],
  }
  assert.ok(body({ desired, release_bundle: 'AAAA' }))
  assert.ok(body({ desired, release_bundle: 'AAAA', approval_bundle: 'AAAA' }))
  assert.equal(body({ desired }), false, 'the release bundle is required')
  assert.equal(body({ desired, release_bundle: 'AAAA', company_state: 'active' }), false)
  assert.equal(body({ desired, release_bundle: 'not base64!' }), false)
})

// @obligation UE-06
// @obligation AC-8
void test('UE-06 AC-8: a rollback request and a viewing link are closed signed documents', () => {
  const rollback = read('conformance/rollback-request/pass/request.json')
  assert.ok(checkRollbackRequest(rollback).ok)
  assert.ok(readRollbackRequest(rollback).ok)
  assert.equal(checkRollbackRequest({ ...rollback, rebuild: true }).ok, false)
  assert.equal(checkRollbackRequest({ ...rollback, target_release_digest: 'previous' }).ok, false)
  assert.equal(checkRollbackRequest({ ...rollback, contract_version: '2' }).ok, false)
  const link = read('conformance/view-link/pass/names.json')
  assert.ok(checkViewLink(link).ok)
  assert.ok(readViewLink(link).ok)
  assert.equal(checkViewLink({ ...link, purpose: 'changes' }).ok, false)
  assert.equal(checkViewLink({ ...link, purpose: 'everything' }).ok, false)
  assert.equal(checkViewLink({ ...link, person: 'qa.lead@acme-shop.com' }).ok, false)
  const { audience: dropped, ...noAudience } = link
  assert.ok(dropped !== undefined)
  assert.equal(checkViewLink(noAudience).ok, false)
})
